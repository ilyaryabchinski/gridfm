package operations

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// errNotRecyclable reports an entry the Recycle Bin cannot hold, such as
// one on a network share. The entry is left in place: trash never turns
// into a permanent delete.
var errNotRecyclable = errors.New("the Recycle Bin cannot hold this item")

// trashItem sends src to the Recycle Bin. The shell owns collision
// handling and restore metadata, so there are no conflicts to resolve.
func trashItem(ctx context.Context, src string, _ conflictResolver, _ func(done, total int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := recycle(src)

	return err
}

// HRESULT values and shell flags used below, named as in the Windows SDK.
const (
	hrOK             = 0
	hrFalse          = 1
	hrNoInterface    = 0x80004002
	hrAbort          = 0x80004004
	hrRPCChangedMode = 0x80010106

	clsctxAll = 0x17

	fofSilent            = 0x0004
	fofNoConfirmation    = 0x0010
	fofAllowUndo         = 0x0040
	fofNoErrorUI         = 0x0400
	fofxRecycleOnDelete  = 0x00080000
	fofxEarlyFailure     = 0x00100000
	recycleOperationFlag = fofSilent | fofNoConfirmation | fofAllowUndo |
		fofNoErrorUI | fofxRecycleOnDelete | fofxEarlyFailure

	// tsfDeleteRecycleIfPossible is set on a delete that will recycle; the
	// shell clears it when the delete would be permanent.
	tsfDeleteRecycleIfPossible = 0x80

	sigdnFileSysPath = 0x80058000
)

// Vtable slots of the COM methods called here.
const (
	slotRelease = 2

	slotItemGetDisplayName = 5

	slotOpAdvise            = 3
	slotOpSetOperationFlags = 5
	slotOpDeleteItem        = 18
	slotOpPerformOperations = 21
	slotOpGetAnyAborted     = 22
)

var (
	clsidFileOperation = windows.GUID{Data1: 0x3ad05575, Data2: 0x8857, Data3: 0x4850,
		Data4: [8]byte{0x92, 0x77, 0x11, 0xb8, 0x5b, 0xdb, 0x8e, 0x09}}
	iidFileOperation = windows.GUID{Data1: 0x947aab5f, Data2: 0x0a5c, Data3: 0x4c13,
		Data4: [8]byte{0xb4, 0xd6, 0x4b, 0xf7, 0x83, 0x6f, 0xc9, 0xf8}}
	iidShellItem = windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee,
		Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	iidProgressSink = windows.GUID{Data1: 0x04b0f1a7, Data2: 0x9490, Data3: 0x44bc,
		Data4: [8]byte{0x96, 0xe1, 0x42, 0x96, 0xa3, 0x12, 0x52, 0xe2}}
	iidUnknown = windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}

	procCoCreateInstance            = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	procSHCreateItemFromParsingName = windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName")
)

// comObject is a COM interface pointer owned by the system.
type comObject struct {
	vtbl *[32]uintptr
}

// call invokes a vtable slot.
//
//go:uintptrescapes
func (o *comObject) call(slot int, args ...uintptr) uintptr {
	all := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	hr, _, _ := syscall.SyscallN(o.vtbl[slot], all...)

	return hr
}

func (o *comObject) release() { o.call(slotRelease) }

// hresultError converts a failed HRESULT to an error; success codes other
// than S_OK are still successes.
func hresultError(hr uintptr) error {
	if int32(uint32(hr)) >= 0 { //nolint:gosec // an HRESULT is a signed 32-bit value
		return nil
	}

	return syscall.Errno(uint32(hr)) //nolint:gosec // see above
}

// recycleSink is the IFileOperationProgressSink watching one delete. It
// vetoes a delete that would be permanent and records where the entry
// went. Its first field must be the vtable pointer.
type recycleSink struct {
	vtbl *[19]uintptr

	refused bool
	status  uintptr
	dest    string
}

// sinkVtable builds the sink's method table once: callback slots are a
// limited process-wide resource that is never freed.
var sinkVtable = sync.OnceValue(func() *[19]uintptr {
	three := syscall.NewCallback(func(_ *recycleSink, _, _ uintptr) uintptr { return hrOK })
	four := syscall.NewCallback(func(_ *recycleSink, _, _, _ uintptr) uintptr { return hrOK })
	one := syscall.NewCallback(func(_ *recycleSink) uintptr { return hrOK })
	// Go owns the sink's lifetime, so the reference count is constant.
	refs := syscall.NewCallback(func(_ *recycleSink) uintptr { return 1 })

	return &[19]uintptr{
		0:  syscall.NewCallback(sinkQueryInterface),
		1:  refs,
		2:  refs,
		3:  one,                                                                                   // StartOperations
		4:  syscall.NewCallback(func(_ *recycleSink, _ uintptr) uintptr { return hrOK }),          // FinishOperations
		5:  four,                                                                                  // PreRenameItem
		6:  syscall.NewCallback(func(_ *recycleSink, _, _, _, _, _ uintptr) uintptr { return 0 }), // PostRenameItem
		7:  syscall.NewCallback(func(_ *recycleSink, _, _, _, _ uintptr) uintptr { return hrOK }), // PreMoveItem
		8:  syscall.NewCallback(func(_ *recycleSink, _, _, _, _, _, _ uintptr) uintptr { return 0 }),
		9:  syscall.NewCallback(func(_ *recycleSink, _, _, _, _ uintptr) uintptr { return hrOK }), // PreCopyItem
		10: syscall.NewCallback(func(_ *recycleSink, _, _, _, _, _, _ uintptr) uintptr { return 0 }),
		11: syscall.NewCallback(sinkPreDelete),
		12: syscall.NewCallback(sinkPostDelete),
		13: four, // PreNewItem
		14: syscall.NewCallback(func(_ *recycleSink, _, _, _, _, _, _, _ uintptr) uintptr { return 0 }),
		15: three, // UpdateProgress
		16: one,   // ResetTimer
		17: one,   // PauseTimer
		18: one,   // ResumeTimer
	}
})

func sinkQueryInterface(sink *recycleSink, iid *windows.GUID, out *uintptr) uintptr {
	if *iid != iidUnknown && *iid != iidProgressSink {
		*out = 0

		return hrNoInterface
	}
	*out = uintptr(unsafe.Pointer(sink))

	return hrOK
}

func sinkPreDelete(sink *recycleSink, flags uintptr, _ uintptr) uintptr {
	if uint32(flags)&tsfDeleteRecycleIfPossible == 0 { //nolint:gosec // DWORD argument
		sink.refused = true

		return hrAbort
	}

	return hrOK
}

func sinkPostDelete(sink *recycleSink, _, _ uintptr, status uintptr, created *comObject) uintptr {
	sink.status = status
	if created != nil {
		sink.dest = displayPath(created)
	}

	return hrOK
}

// displayPath returns the filesystem path of a shell item, empty when it
// has none.
func displayPath(item *comObject) string {
	var name *uint16
	hr := item.call(slotItemGetDisplayName, sigdnFileSysPath, uintptr(unsafe.Pointer(&name)))
	if hresultError(hr) != nil || name == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(name))

	return windows.UTF16PtrToString(name)
}

// recycle moves path to the Recycle Bin and returns where it landed.
func recycle(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve %q: %w", path, err)
	}

	// COM state belongs to the OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	initErr := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	switch {
	case initErr == nil, errors.Is(initErr, syscall.Errno(hrFalse)):
		defer windows.CoUninitialize()
	case errors.Is(initErr, syscall.Errno(hrRPCChangedMode)):
		// Already initialized in the other mode, which works too.
	default:
		return "", fmt.Errorf("trash %q: initialize COM: %w", path, initErr)
	}

	dest, err := recycleWithShell(abs)
	if err != nil {
		return "", fmt.Errorf("trash %q: %w", path, err)
	}

	return dest, nil
}

func recycleWithShell(abs string) (string, error) {
	name, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return "", err
	}

	var item *comObject
	hr, _, _ := procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&item)))
	if err := hresultError(hr); err != nil {
		return "", err
	}
	defer item.release()

	var op *comObject
	hr, _, _ = procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOperation)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidFileOperation)), uintptr(unsafe.Pointer(&op)))
	if err := hresultError(hr); err != nil {
		return "", err
	}

	// The shell keeps the sink's address until op is released, so the
	// release must run before the unpin.
	sink := &recycleSink{vtbl: sinkVtable()}
	var pinner runtime.Pinner
	pinner.Pin(sink)
	defer pinner.Unpin()
	defer op.release()

	var cookie uint32
	if err := hresultError(op.call(slotOpAdvise,
		uintptr(unsafe.Pointer(sink)), uintptr(unsafe.Pointer(&cookie)))); err != nil {
		return "", err
	}
	if err := hresultError(op.call(slotOpSetOperationFlags, recycleOperationFlag)); err != nil {
		return "", err
	}
	if err := hresultError(op.call(slotOpDeleteItem, uintptr(unsafe.Pointer(item)), 0)); err != nil {
		return "", err
	}

	performErr := hresultError(op.call(slotOpPerformOperations))
	if sink.refused {
		return "", errNotRecyclable
	}
	if err := hresultError(sink.status); err != nil {
		return "", err
	}
	if performErr != nil {
		return "", performErr
	}

	var aborted int32
	if err := hresultError(op.call(slotOpGetAnyAborted, uintptr(unsafe.Pointer(&aborted)))); err != nil {
		return "", err
	}
	if aborted != 0 {
		return "", errors.New("the shell aborted the operation")
	}
	if sink.dest == "" {
		return "", errors.New("the shell did not report a Recycle Bin entry")
	}

	return sink.dest, nil
}
