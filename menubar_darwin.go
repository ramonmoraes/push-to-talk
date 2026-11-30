package main

/*
#cgo LDFLAGS: -framework Cocoa -framework Symbols
#include "menubar_darwin.h"
*/
import "C"

type MicrophoneIndicator int

const (
	IndicatorIdle         MicrophoneIndicator = C.PTTIndicatorIdle
	IndicatorRecording    MicrophoneIndicator = C.PTTIndicatorRecording
	IndicatorTranscribing MicrophoneIndicator = C.PTTIndicatorTranscribing
)

var (
	menuBarOpenWindowClicked = func() {}
	menuBarShowLogsClicked   = func() {}
	menuBarQuitClicked       = func() {}
)

func installMenuBarIcon(onOpenWindow, onShowLogs, onQuit func()) {
	menuBarOpenWindowClicked, menuBarShowLogsClicked, menuBarQuitClicked = onOpenWindow, onShowLogs, onQuit
	C.pttInstallMenuBarIcon()
}

func showIndicator(indicator MicrophoneIndicator) { C.pttShowIndicator(C.int(indicator)) }

func bringAppToFront() { C.pttBringAppToFront() }

//export goMenuBarOpenWindowClicked
func goMenuBarOpenWindowClicked() { go menuBarOpenWindowClicked() }

//export goMenuBarShowLogsClicked
func goMenuBarShowLogsClicked() { go menuBarShowLogsClicked() }

//export goMenuBarQuitClicked
func goMenuBarQuitClicked() { go menuBarQuitClicked() }
