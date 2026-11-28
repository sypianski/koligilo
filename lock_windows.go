//go:build windows

package main

import (
	"errors"
	"os"
	"syscall"
)

// errSharingViolation = ERROR_SHARING_VIOLATION (32); stałej nie ma w pakiecie syscall.
const errSharingViolation = syscall.Errno(32)

// openLockFile na Windowsie: plik otwarty BEZ współdzielenia (dwMode 0) —
// drugi proces dostaje ERROR_SHARING_VIOLATION. Bez zależności od x/sys.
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

func lockFile(f *os.File) error { return nil } // wyłączność daje już openLockFile
