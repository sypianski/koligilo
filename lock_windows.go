//go:build windows

package main

import (
	"errors"
	"os"
	"syscall"
)

// errSharingViolation = ERROR_SHARING_VIOLATION (32); the constant is missing from the syscall package.
const errSharingViolation = syscall.Errno(32)

// openLockFile on Windows: the file is opened WITHOUT sharing (dwMode 0) --
// a second process gets ERROR_SHARING_VIOLATION. No dependency on x/sys.
func openLockFile(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		if errors.Is(err, errSharingViolation) {
			return nil, errLocked
		}
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

func lockFile(f *os.File) error { return nil } // exclusivity is already provided by openLockFile
