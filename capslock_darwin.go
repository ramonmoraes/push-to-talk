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

var talkKeyEdges = make(chan talkKeyEdge, talkKeyEdgeBuffer)

//export goTalkKeyWentDown
func goTalkKeyWentDown() { sendTalkKeyEdgeWithoutBlockingTheEventTap(talkKeyWentDown) }

//export goTalkKeyWentUp
func goTalkKeyWentUp() { sendTalkKeyEdgeWithoutBlockingTheEventTap(talkKeyWentUp) }

func sendTalkKeyEdgeWithoutBlockingTheEventTap(edge talkKeyEdge) {
	select {
	case talkKeyEdges <- edge:
	default:
	}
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
	askedForPermission := false
	for C.pttStartTalkKeyTap(macVirtualKeyCodeF18) == 0 {
		if !askedForPermission {
			k.logf("Caps Lock push-to-talk needs the Accessibility permission (System Settings > Privacy & Security > Accessibility)")
			C.pttAskForAccessibilityPermission()
			askedForPermission = true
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
