package main

/*
#cgo LDFLAGS: -framework Cocoa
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
	menuBarQuitClicked       = func() {}
)

func installMenuBarIcon(onOpenWindow, onQuit func()) {
	menuBarOpenWindowClicked, menuBarQuitClicked = onOpenWindow, onQuit
	C.pttInstallMenuBarIcon()
}

func showIndicator(indicator MicrophoneIndicator) { C.pttShowIndicator(C.int(indicator)) }

func bringAppToFront() { C.pttBringAppToFront() }

//export goMenuBarOpenWindowClicked
func goMenuBarOpenWindowClicked() { go menuBarOpenWindowClicked() }

//export goMenuBarQuitClicked
func goMenuBarQuitClicked() { go menuBarQuitClicked() }
