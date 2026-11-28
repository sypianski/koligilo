package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// errLocked: katalog danych używa już inny proces koligilo.
var errLocked = errors.New("katalog danych jest zajęty")

// lockDataDir (TASK-70) zakłada blokadę na <dane>/.lock. Dwa procesy na tym
// samym state.json (np. `admin-token` albo `import` przy działającym `serve`)
// nadpisywałyby sobie stan: proces z pamięci zapisałby starą kopię (stary
// token admina, zgubione urządzenia). Błąd mówi wprost, co zrobić.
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
