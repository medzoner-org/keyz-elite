//go:build unix

package localprofile

import "os"

// publish hard-links the document to its final name. Link refuses to replace an
// existing path, which is what keeps a published revision immutable.
func publish(root *os.Root, temp, name string) error {
	if err := root.Link(temp, name); err != nil {
		return err
	}
	// A leftover temporary file after a failed removal is harmless: it is
	// never read and the next Append removes it before publishing.
	_ = root.Remove(temp)
	return nil
}
