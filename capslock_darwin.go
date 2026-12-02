package main

/*
#cgo LDFLAGS: -framework Cocoa -framework ApplicationServices -framework IOKit
#include "capslock_darwin.h"
*/
import "C"

import (
	"fmt"
	"os/exec"
	"sync"
	"time"
)

const (
	hidutilPath                              = "/usr/bin/hidutil"
	hidUsageCapsLock                         = 0x700000039
	hidUsageF18                              = 0x70000006D
	macVirtualKeyCodeF18                     = 79
	waitBetweenAccessibilityPermissionChecks = 2 * time.Second
	talkKeyEdgeBuffer                        = 64
)

var (
	talkKeyEdges    = make(chan talkKeyEdge, talkKeyEdgeBuffer)
	webhookKeyEdges = make(chan talkKeyEdge, webhookKeyEdgeBuffer)
)

//export goTalkKeyWentDown
func goTalkKeyWentDown() { sendKeyEdgeWithoutBlockingTheEventTap(talkKeyEdges, talkKeyWentDown) }

//export goTalkKeyWentUp
func goTalkKeyWentUp() { sendKeyEdgeWithoutBlockingTheEventTap(talkKeyEdges, talkKeyWentUp) }

//export goWebhookKeyWentDown
func goWebhookKeyWentDown() { sendKeyEdgeWithoutBlockingTheEventTap(webhookKeyEdges, talkKeyWentDown) }

//export goWebhookKeyWentUp
func goWebhookKeyWentUp() { sendKeyEdgeWithoutBlockingTheEventTap(webhookKeyEdges, talkKeyWentUp) }

//export goWebhookKeyUsedInAShortcut
func goWebhookKeyUsedInAShortcut() {
	sendKeyEdgeWithoutBlockingTheEventTap(webhookKeyEdges, talkKeyUsedInAShortcut)
}

func sendKeyEdgeWithoutBlockingTheEventTap(edges chan<- talkKeyEdge, edge talkKeyEdge) {
	select {
	case edges <- edge:
	default:
	}
}

func listenForWebhookKey(hotkey webhookHotkey) {
	C.pttListenForWebhookKey(C.int(hotkey.KeyCode), C.ulonglong(hotkey.DeviceModifierMask))
}

func capsLockSendsF18Mapping() string {
	return fmt.Sprintf(`{"UserKeyMapping":[{"HIDKeyboardModifierMappingSrc":%d,"HIDKeyboardModifierMappingDst":%d}]}`, hidUsageCapsLock, hidUsageF18)
}

const capsLockBackToNormalMapping = `{"UserKeyMapping":[]}`

func setKeyMapping(mapping string) error {
	output, err := exec.Command(hidutilPath, "property", "--set", mapping).CombinedOutput()
	if err != nil {
		return fmt.Errorf("hidutil: %v: %s", err, output)
	}
	return nil
}

type capsLockTalkKey struct {
	mu                       sync.Mutex
	released                 bool
	stopWaitingForPermission chan struct{}
	logf                     func(format string, args ...any)
}

func startCapsLockTalkKey(logf func(format string, args ...any)) *capsLockTalkKey {
	key := &capsLockTalkKey{stopWaitingForPermission: make(chan struct{}), logf: logf}
	go key.waitForPermissionThenTakeOverCapsLock()
	return key
}

func (k *capsLockTalkKey) waitForPermissionThenTakeOverCapsLock() {
	var lastReported permissionState
	for C.pttStartTalkKeyTap(macVirtualKeyCodeF18) == 0 {
		if now := currentPermissions(); now != lastReported {
			k.reportAndAskForMissingPermission(now)
			lastReported = now
		}
		select {
		case <-k.stopWaitingForPermission:
			return
		case <-time.After(waitBetweenAccessibilityPermissionChecks):
		}
	}
	if err := k.remapCapsLockUnlessReleased(); err != nil {
		k.logf("could not take over Caps Lock: %v", err)
		C.pttStopTalkKeyTap()
		return
	}
	k.logf("hold Caps Lock to talk")
}

type permissionState struct {
	checked         bool
	accessibility   bool
	inputMonitoring bool
}

func currentPermissions() permissionState {
	return permissionState{
		checked:         true,
		accessibility:   C.pttHasAccessibilityPermission() == 1,
		inputMonitoring: C.pttHasInputMonitoringPermission() == 1,
	}
}

func (k *capsLockTalkKey) reportAndAskForMissingPermission(now permissionState) {
	k.logf("Caps Lock key hook could not start: accessibility=%v input monitoring=%v", now.accessibility, now.inputMonitoring)
	switch {
	case !now.accessibility:
		k.logf("grant Accessibility in System Settings > Privacy & Security > Accessibility; if push-to-talk is already on there, it was granted to an older build: run `make reset-permissions` and relaunch")
		C.pttAskForAccessibilityPermission()
	case !now.inputMonitoring:
		k.logf("grant Input Monitoring in System Settings > Privacy & Security > Input Monitoring")
		C.pttAskForInputMonitoringPermission()
	default:
		k.logf("both permissions look granted but macOS still refused the key hook; run `make reset-permissions`, relaunch and grant them again")
	}
}

func (k *capsLockTalkKey) remapCapsLockUnlessReleased() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.released {
		return nil
	}
	return setKeyMapping(capsLockSendsF18Mapping())
}

func (k *capsLockTalkKey) Release() {
	k.mu.Lock()
	if k.released {
		k.mu.Unlock()
		return
	}
	k.released = true
	close(k.stopWaitingForPermission)
	err := setKeyMapping(capsLockBackToNormalMapping)
	k.mu.Unlock()
	if err != nil {
		k.logf("could not give Caps Lock back: %v", err)
	}
	C.pttStopTalkKeyTap()
}

func toggleCapsLockLikeANormalPress() { C.pttToggleCapsLock() }
