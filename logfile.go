package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

const (
	logFileName                = "push-to-talk.log"
	previousSessionLogFileName = "push-to-talk.previous.log"
	logTimestampLayout         = "2006-01-02 15:04:05.000"
)

func logDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	return filepath.Join(home, "Library", "Logs", "Push to Talk")
}

func logFilePath() string { return filepath.Join(logDir(), logFileName) }

type terminalAndFileLogger struct {
	mu  sync.Mutex
	out io.Writer
}

func newTerminalAndFileLogger() *terminalAndFileLogger {
	logger := &terminalAndFileLogger{out: os.Stdout}
	if err := os.MkdirAll(logDir(), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "push-to-talk: logging to the terminal only: %v\n", err)
		return logger
	}
	_ = os.Rename(logFilePath(), filepath.Join(logDir(), previousSessionLogFileName))
	file, err := os.Create(logFilePath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "push-to-talk: logging to the terminal only: %v\n", err)
		return logger
	}
	logger.out = io.MultiWriter(os.Stdout, file)
	return logger
}

func (l *terminalAndFileLogger) write(level, message string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(l.out, "%s %-7s %s\n", time.Now().Format(logTimestampLayout), level, message)
}

func (l *terminalAndFileLogger) Print(message string)   { l.write("", message) }
func (l *terminalAndFileLogger) Trace(message string)   { l.write("TRACE", message) }
func (l *terminalAndFileLogger) Debug(message string)   { l.write("DEBUG", message) }
func (l *terminalAndFileLogger) Info(message string)    { l.write("INFO", message) }
func (l *terminalAndFileLogger) Warning(message string) { l.write("WARNING", message) }
func (l *terminalAndFileLogger) Error(message string)   { l.write("ERROR", message) }
func (l *terminalAndFileLogger) Fatal(message string) {
	l.write("FATAL", message)
	os.Exit(1)
}

func openLogInConsoleSoItUpdatesLive() error {
	return exec.Command("open", "-a", "Console", logFilePath()).Run()
}
