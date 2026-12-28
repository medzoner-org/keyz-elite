package evdevjournal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// NodeInstance identifies a node discovered and verified by the evdev adapter.
// SysfsPath is the canonical input device path, not a /dev/eventN alias.
type NodeInstance struct {
	SysfsPath    string
	DeviceNumber string
	Inode        uint64
}

// Identify derives an opaque equality token, not an authentication credential.
// The trusted caller acquires the kernel boot ID and the verified sysfs pair;
// neither paths nor node-selection data are recovered from the journal token.
func Identify(bootID string, pair [2]NodeInstance) (InstanceID, error) {
	if !validBootID(bootID) {
		return "", fmt.Errorf("%w: invalid kernel boot ID", ErrInvalid)
	}
	for _, node := range pair {
		if node.Inode == 0 || !filepath.IsAbs(node.SysfsPath) || len(node.SysfsPath) > maxBytes ||
			filepath.Clean(node.SysfsPath) != node.SysfsPath || !validIdentifier(node.DeviceNumber, maxInterface) {
			return "", fmt.Errorf("%w: incomplete node identity", ErrInvalid)
		}
	}
	if pair[0].SysfsPath == pair[1].SysfsPath || pair[0].DeviceNumber == pair[1].DeviceNumber {
		return "", fmt.Errorf("%w: duplicate node identity", ErrInvalid)
	}
	if pair[0].SysfsPath > pair[1].SysfsPath {
		pair[0], pair[1] = pair[1], pair[0]
	}
	data, err := json.Marshal(struct {
		Boot string
		Pair [2]NodeInstance
	}{bootID, pair})
	if err != nil {
		return "", fmt.Errorf("encode recovery identity: %w", err)
	}
	return InstanceID(fmt.Sprintf("evdev-boot-v1:%x", sha256.Sum256(data))), nil
}

func validBootID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return false
	}
	compact := strings.ReplaceAll(value, "-", "")
	if len(compact) != 32 || compact == strings.Repeat("0", 32) {
		return false
	}
	_, err := hex.DecodeString(compact)
	return err == nil
}
