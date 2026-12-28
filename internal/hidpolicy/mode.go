// Package hidpolicy gates hardware access at application entry points.
package hidpolicy

import (
	"errors"
	"fmt"
	"os"
)

type Access uint8

const (
	Read Access = iota + 1
	Write
)

const Environment = "KEYZ_HID_MODE"

var ErrDisabled = errors.New("HID access disabled by KEYZ_HID_MODE")
var ErrReadOnly = errors.New("HID writes disabled by KEYZ_HID_MODE=read-only")

// Check rejects unknown modes before any hardware operation. Changing the
// environment controls new invocations; cancellation handles live operations.
func Check(access Access) error {
	if access != Read && access != Write {
		return ErrDisabled
	}
	switch os.Getenv(Environment) {
	case "", "enabled":
		return nil
	case "read-only":
		if access == Write {
			return ErrReadOnly
		}
		return nil
	case "off":
		return ErrDisabled
	default:
		return fmt.Errorf("%w: unknown mode (enabled, read-only, or off)", ErrDisabled)
	}
}
