package places

import "golang.org/x/sys/windows"

// Mounts returns the drives with a letter. Removable and optical drives
// appear only while they hold a medium. Network drives are listed without
// contacting them, since an unreachable server can block for a long time.
func Mounts() []Place {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}

	var drives []Place
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		letter := string(rune('A'+i)) + ":"
		root := letter + `\`
		name, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}

		kind := windows.GetDriveType(name)
		if kind == windows.DRIVE_REMOTE {
			drives = append(drives, Place{Label: letter + " network", Path: root})

			continue
		}

		volume, ready := volumeLabel(name)
		if !ready && kind != windows.DRIVE_FIXED {
			continue
		}
		label := letter
		if volume != "" {
			label += " " + volume
		}
		drives = append(drives, Place{Label: label, Path: root})
	}

	return drives
}

func volumeLabel(root *uint16) (string, bool) {
	var label [windows.MAX_PATH + 1]uint16
	if err := windows.GetVolumeInformation(root, &label[0], uint32(len(label)), nil, nil, nil, nil, 0); err != nil {
		return "", false
	}

	return windows.UTF16ToString(label[:]), true
}
