package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionNeverTouchesTheDevice(t *testing.T) {
	stubDiscover(t)
	for _, arg := range []string{"version", "--version"} {
		var out bytes.Buffer
		if err := run(t.Context(), []string{arg}, &out); err != nil || !strings.HasPrefix(out.String(), "keyz ") {
			t.Fatalf("%q, %v", &out, err)
		}
	}
}
