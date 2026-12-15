package storage

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// External readers on Windows may briefly deny replacement. Retry only the
// already synced temporary file, never the transaction or a delete of its target.
func renameCommittedFile(oldpath, newpath string) error {
	const attempts = 11
	for attempt := 0; ; attempt++ {
		err := os.Rename(oldpath, newpath)
		if err == nil || attempt == attempts-1 ||
			(!errors.Is(err, syscall.ERROR_ACCESS_DENIED) && !errors.Is(err, syscall.Errno(32))) {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}
