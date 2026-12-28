package localprofile

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ExportFile publishes a private v1 document at a new destination selected
// by the caller. It never replaces an existing entry, including a symlink.
func (p Profile) ExportFile(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("an absolute local profile destination is required")
	}
	raw, err := p.Export()
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	return publishDocument(root, fmt.Sprintf(".keyz-profile-%s", rand.Text()), filepath.Base(path), raw)
}
