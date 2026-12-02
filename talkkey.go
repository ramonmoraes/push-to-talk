package main

import "time"

const holdLongerThanThisToTalk = 200 * time.Millisecond

type talkKeyEdge int

const (
	talkKeyWentDown talkKeyEdge = iota
	talkKeyWentUp
	talkKeyUsedInAShortcut
)

type talkKeyGestures struct {
	pressed     func()
	tapped      func()
	holdStarted func()
	holdEnded   func()
}

type talkKeyState int

const (
	talkKeyUp talkKeyState = iota
	talkKeyDownTapOrHoldUndecided
	talkKeyHeldToTalk
	talkKeyPartOfAShortcut
)

func turnTalkKeyEdgesIntoGestures(edges <-chan talkKeyEdge, tapOrHoldThreshold time.Duration, gestures talkKeyGestures) {
	state := talkKeyUp
	var heldPastThreshold <-chan time.Time
	for {
		select {
		case edge, open := <-edges:
			if !open {
				if state == talkKeyHeldToTalk {
					gestures.holdEnded()
				}
				return
			}
			switch {
			case edge == talkKeyWentDown && state == talkKeyUp:
				state = talkKeyDownTapOrHoldUndecided
				heldPastThreshold = time.After(tapOrHoldThreshold)
				gestures.pressed()
			case edge == talkKeyWentUp && state == talkKeyDownTapOrHoldUndecided:
				state = talkKeyUp
				heldPastThreshold = nil
				gestures.tapped()
			case edge == talkKeyWentUp && state == talkKeyHeldToTalk:
				state = talkKeyUp
				gestures.holdEnded()
			case edge == talkKeyUsedInAShortcut && state == talkKeyDownTapOrHoldUndecided:
				state = talkKeyPartOfAShortcut
				heldPastThreshold = nil
				gestures.tapped()
			case edge == talkKeyWentUp && state == talkKeyPartOfAShortcut:
				state = talkKeyUp
			}
		case <-heldPastThreshold:
			heldPastThreshold = nil
			state = talkKeyHeldToTalk
			gestures.holdStarted()
		}
	}
}
