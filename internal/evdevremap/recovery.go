package evdevremap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"keyz-elite-400/internal/evdevjournal"
	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/remap"
)

// ReadRecoveryStatus checks an already loaded journal against this boot and
// keyboard pair. It never writes keymaps or changes the journal.
func ReadRecoveryStatus(ctx context.Context, entry evdevjournal.Entry) (remap.RecoveryState, error) {
	if err := ctx.Err(); err != nil {
		return remap.RecoveryUnverified, err
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return remap.RecoveryUnverified, fmt.Errorf("read kernel boot ID: %w", err)
	}
	return inspectRecovery(ctx, linuxKernel{}, "/sys/class/input", "/dev/input", strings.TrimSpace(string(boot)), entry)
}

// inspectRecovery opens only the independently discovered pair, with no write
// access. The boot ID must come from the running kernel, never the journal.
func inspectRecovery(ctx context.Context, k kernel, sysRoot, devRoot, bootID string, entry evdevjournal.Entry) (state remap.RecoveryState, err error) {
	t, err := openRecoveryPair(ctx, k, sysRoot, devRoot, bootID, entry, inspectionOnly)
	if err != nil {
		return remap.RecoveryUnverified, err
	}
	defer func() {
		if closeErr := t.Close(); closeErr != nil {
			state = remap.RecoveryUnverified
			err = errors.Join(err, closeErr)
		}
	}()
	if err := t.verifyRecoveryEntry(bootID, entry); err != nil {
		return remap.RecoveryUnverified, err
	}
	state, err = remap.New(t).InspectRecovery(ctx, entry.Plan)
	if err != nil {
		return remap.RecoveryUnverified, err
	}
	// A node can disappear or be recycled during a table read, including
	// the last one before finalization. Check both identities again before
	// accepting those reads as proof for the journaled instance.
	if err := t.verifyRecoveryEntry(bootID, entry); err != nil {
		return remap.RecoveryUnverified, err
	}
	if err := ctx.Err(); err != nil {
		return remap.RecoveryUnverified, err
	}
	return state, nil
}

// Recovery may find the Caps Lock capability removed by the first write.
// The journal names are candidates only: match the complete boot and sysfs
// identity before opening anything, and verify kernel identity at open.
func openRecoveryPair(ctx context.Context, k kernel, sysRoot, devRoot, bootID string, entry evdevjournal.Entry, access nodeAccess) (*Transport, error) {
	var candidates [2]candidate
	var instances [2]evdevjournal.NodeInstance
	for i, change := range entry.Plan.Changes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := string(change.Interface)
		if !nodeName.MatchString(name) {
			return nil, ErrInstance
		}
		node, ok, err := inspectNode(sysRoot, name, false)
		if err != nil || !ok {
			return nil, errors.Join(ErrInstance, err)
		}
		candidates[i] = node
		instances[i] = node.journalIdentity()
	}
	instance, err := evdevjournal.Identify(bootID, instances)
	if err != nil || instance != entry.Instance || candidates[0].usbParent != candidates[1].usbParent {
		return nil, errors.Join(ErrInstance, err)
	}
	return openCandidates(ctx, k, sysRoot, devRoot, access, candidates)
}

func (t *Transport) verifyRecoveryEntry(bootID string, entry evdevjournal.Entry) error {
	instance, err := t.recoveryIdentity(bootID)
	if err != nil {
		return err
	}
	if instance != entry.Instance {
		return fmt.Errorf("journal does not match this boot and keyboard pair: %w", ErrInstance)
	}
	for i, change := range entry.Plan.Changes {
		if change.Interface != inputplan.InterfaceID(t.nodes[i].name) {
			return fmt.Errorf("journal interfaces do not match the verified pair: %w", ErrInstance)
		}
	}
	return nil
}

func (t *Transport) recoveryIdentity(bootID string) (evdevjournal.InstanceID, error) {
	var pair [2]evdevjournal.NodeInstance
	for i, n := range t.nodes {
		if err := n.verify(t.sysRoot); err != nil {
			return "", err
		}
		pair[i] = n.journalIdentity()
	}
	return evdevjournal.Identify(bootID, pair)
}

func (c candidate) journalIdentity() evdevjournal.NodeInstance {
	return evdevjournal.NodeInstance{SysfsPath: c.instance, DeviceNumber: string(c.device), Inode: c.inode}
}
