package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// errLocked: the data directory is already in use by another koligilo process.
var errLocked = errors.New("katalog danych jest zajęty")

// lockDataDir (TASK-70) takes a lock on <data>/.lock. Two processes on the
// same state.json (e.g. `admin-token` or `import` while `serve` is running)
// would overwrite each other's state: the in-memory process would write an old copy (old
// admin token, lost devices). The error says plainly what to do.
func lockDataDir(dir string) (*os.File, error) {
	path := filepath.Join(dir, ".lock")
	f, err := openLockFile(path)
	if err == nil {
		err = lockFile(f)
		if err != nil {
			f.Close()
		}
	}
	if errors.Is(err, errLocked) {
		return nil, fmt.Errorf("katalog danych %s jest używany przez inny proces koligilo — zatrzymaj go (np. serwer) i spróbuj ponownie", dir)
	}
	return f, err
}
