package main

/*
#cgo LDFLAGS: -framework Cocoa -framework QuartzCore
#include <stdlib.h>
#include "menubar_darwin.h"
*/
import "C"

import "unsafe"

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
	menuBarModelChosen       = func(modelID string) {}
	menuBarWebhookHotkey     = func(hotkeyID string) {}
	menuBarConfigureWebhook  = func() {}
	menuBarOpenOutbox        = func() {}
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

func onModelChosenFromMenuBar(handler func(modelID string)) { menuBarModelChosen = handler }

func listModelsInMenuBar(models []ModelInfo, chosenID string) {
	C.pttClearModelMenu()
	for _, model := range models {
		id, title, detail := C.CString(model.ID), C.CString(model.FullName), C.CString(model.LiveTextMethod)
		chosen := 0
		if model.ID == chosenID {
			chosen = 1
		}
		C.pttAddModelMenuItem(id, title, detail, C.int(chosen))
		C.free(unsafe.Pointer(id))
		C.free(unsafe.Pointer(title))
		C.free(unsafe.Pointer(detail))
	}
}

//export goMenuBarModelChosen
func goMenuBarModelChosen(modelID *C.char) {
	id := C.GoString(modelID)
	go menuBarModelChosen(id)
}

func onWebhookMenuChoices(hotkeyChosen func(hotkeyID string), configureClicked, outboxClicked func()) {
	menuBarWebhookHotkey, menuBarConfigureWebhook, menuBarOpenOutbox = hotkeyChosen, configureClicked, outboxClicked
}

func showOutboxWaitingInMenuBar(waiting int) { C.pttShowOutboxWaiting(C.int(waiting)) }

//export goMenuBarOpenOutboxClicked
func goMenuBarOpenOutboxClicked() { go menuBarOpenOutbox() }

func listWebhookHotkeysInMenuBar(choices []webhookHotkey, chosenID string) {
	C.pttClearWebhookHotkeyMenu()
	for _, choice := range choices {
		id, title := C.CString(choice.ID), C.CString(choice.Title)
		chosen := 0
		if choice.ID == chosenID {
			chosen = 1
		}
		C.pttAddWebhookHotkeyMenuItem(id, title, C.int(chosen))
		C.free(unsafe.Pointer(id))
		C.free(unsafe.Pointer(title))
	}
}

//export goMenuBarWebhookHotkeyChosen
func goMenuBarWebhookHotkeyChosen(hotkeyID *C.char) {
	id := C.GoString(hotkeyID)
	go menuBarWebhookHotkey(id)
}

//export goMenuBarConfigureWebhookClicked
func goMenuBarConfigureWebhookClicked() { go menuBarConfigureWebhook() }
