package ui

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	quiet := func(string, string, any) error { return nil }
	desktopNotify, desktopAlert = quiet, quiet
	os.Exit(m.Run())
}
