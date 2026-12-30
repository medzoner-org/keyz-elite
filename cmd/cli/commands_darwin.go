package main

import "slices"

const usage = "Usage: keyz version | discover | identify | status | animation | power | effects | backup PATH | " +
	"restore PATH | brightness PERCENTAGE BACKUP | effect NAME BACKUP | keys status\n" +
	"This macOS build is experimental and never changes the keys."

func supportsKeys(args []string) bool { return slices.Equal(args, []string{"status"}) }
