package main

const usage = "Usage: keyz version | discover | identify | status | animation | power | effects | backup PATH | " +
	"restore PATH | brightness PERCENTAGE BACKUP | effect NAME BACKUP\n" + keysUsage + "\n" +
	"This Windows build is experimental."

func supportsKeys([]string) bool { return true }
