package main

import (
	"strings"
	"sync"
)

type keyboard interface {
	typeText(text string)
	pressBackspace(times int)
}

type liveTypist struct {
	keyboard keyboard

	mu       sync.Mutex
	target   string
	finished bool
	wake     chan struct{}
	done     chan struct{}
}

func startLiveTypist(keyboard keyboard) *liveTypist {
	typist := &liveTypist{keyboard: keyboard, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go typist.keepTypedTextMatchingTheTarget()
	return typist
}

func onlyCompleteWords(textSoFar string) string {
	lastSpace := strings.LastIndex(textSoFar, " ")
	if lastSpace < 0 {
		return ""
	}
	return textSoFar[:lastSpace+1]
}

func (t *liveTypist) ShowWhileSpeaking(textSoFar string) {
	t.setTarget(onlyCompleteWords(textSoFar), false)
}

func (t *liveTypist) FinishWith(finalText string) {
	t.setTarget(finalText, true)
}

func (t *liveTypist) WaitUntilEverythingIsTyped() { <-t.done }

func (t *liveTypist) setTarget(text string, finished bool) {
	t.mu.Lock()
	if t.finished {
		t.mu.Unlock()
		return
	}
	t.target, t.finished = text, finished
	t.mu.Unlock()
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

func (t *liveTypist) keepTypedTextMatchingTheTarget() {
	defer close(t.done)
	var typed []rune
	for range t.wake {
		t.mu.Lock()
		target, finished := []rune(t.target), t.finished
		t.mu.Unlock()

		keep := lengthOfCommonPrefix(typed, target)
		if wrongTail := len(typed) - keep; wrongTail > 0 {
			t.keyboard.pressBackspace(wrongTail)
		}
		if keep < len(target) {
			t.keyboard.typeText(string(target[keep:]))
		}
		typed = target

		if finished {
			return
		}
	}
}

func lengthOfCommonPrefix(a, b []rune) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}
