package engine

import (
	"os"

	"golang.org/x/sys/unix"
)

// openBackup does not follow a link, nor block on a special file.
func openBackup(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
}

func private(info os.FileInfo) bool { return info.Mode().Perm()&0o077 == 0 }

func syncDirectory(dir *os.File) error { return dir.Sync() }
