package main

import "slices"

const usage = "Usage: keyz version | discover | identify | status | animation | power | effects | backup PATH | keys status\n" +
	"This macOS build is experimental and only reads the keyboard."

// commands are the ones which only read the lighting.
var commands = []string{"discover", "identify", "status", "animation", "power", "effects", "backup"}

func supportsKeys(args []string) bool { return slices.Equal(args, []string{"status"}) }
