// Package fileattr reads the platform-specific facts about an entry that
// fs.FileMode cannot express. It works on metadata already collected and
// never touches the filesystem.
package fileattr

import (
	"io/fs"
	"syscall"

	"golang.org/x/sys/windows"
)

func attributes(info fs.FileInfo) uint32 {
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		return data.FileAttributes
	}

	return 0
}

// Hidden reports the hidden attribute.
func Hidden(info fs.FileInfo) bool {
	return attributes(info)&windows.FILE_ATTRIBUTE_HIDDEN != 0
}

// Junction reports a directory junction or mounted folder: a link to
// another directory that Go reports as an irregular file.
func Junction(info fs.FileInfo) bool {
	return info.Mode()&fs.ModeIrregular != 0 && attributes(info)&windows.FILE_ATTRIBUTE_DIRECTORY != 0
}

// CloudOnly reports a file whose content is not on this computer, such as
// an online-only OneDrive file. Reading it would download it.
func CloudOnly(info fs.FileInfo) bool {
	const remote = windows.FILE_ATTRIBUTE_OFFLINE |
		windows.FILE_ATTRIBUTE_RECALL_ON_OPEN |
		windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS

	return !info.IsDir() && attributes(info)&remote != 0
}
