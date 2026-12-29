package localprofile

import (
	"os"
	"path/filepath"

	"keyz-elite-400/internal/statedir"
)

// publish never replaces an existing file, and returns once the new name is on
// the disk.
func publish(root *os.Root, temp, name string) error {
	return statedir.RenameNew(filepath.Join(root.Name(), temp), filepath.Join(root.Name(), name))
}
