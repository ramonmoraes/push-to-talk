package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogLinesReachTheFileShowLogsOpensAndLastSessionIsKept(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	newTerminalAndFileLogger().Info("first session")
	newTerminalAndFileLogger().Info("second session")

	current, err := os.ReadFile(logFilePath())
	if err != nil {
		t.Fatal(err)
	}
	previous, err := os.ReadFile(filepath.Join(logDir(), previousSessionLogFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(current), "INFO    second session") || strings.Contains(string(current), "first session") {
		t.Fatalf("current log = %q", current)
	}
	if !strings.Contains(string(previous), "first session") {
		t.Fatalf("previous log = %q", previous)
	}
}
