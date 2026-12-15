//go:build !windows

package storage

import "os"

func renameCommittedFile(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}
