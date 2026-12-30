//go:build !windows

// Package fileattr reads the platform-specific facts about an entry that
// fs.FileMode cannot express. It works on metadata already collected and
// never touches the filesystem.
package fileattr

import "io/fs"

// Hidden reports the Windows hidden attribute.
func Hidden(fs.FileInfo) bool { return false }

// Junction reports a Windows directory junction.
func Junction(fs.FileInfo) bool { return false }

// CloudOnly reports a file whose content is not on this computer.
func CloudOnly(fs.FileInfo) bool { return false }
