package main

import (
	"strings"
	"sync"
)

type keyboard interface {
	typeText(text string)
}

type appendOnlyTypist struct {
	keyboard keyboard

	mu                       sync.Mutex
	target                   string
	finished                 bool
	textChangedAfterTypingIt bool
	wake                     chan struct{}
	done                     chan struct{}
}

func startAppendOnlyTypist(keyboard keyboard) *appendOnlyTypist {
	typist := &appendOnlyTypist{keyboard: keyboard, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go typist.typeWhateverExtendsWhatIsAlreadyTyped()
	return typist
}

func (t *appendOnlyTypist) TypeFinishedPhrases(finishedPhrases string) {
	t.setTarget(finishedPhrases, false)
}

func (t *appendOnlyTypist) FinishWith(finalText string) {
	t.setTarget(finalText, true)
}

func (t *appendOnlyTypist) WaitUntilEverythingIsTyped() (textChangedAfterTypingIt bool) {
	<-t.done
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.textChangedAfterTypingIt
}

func (t *appendOnlyTypist) setTarget(text string, finished bool) {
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

func (t *appendOnlyTypist) typeWhateverExtendsWhatIsAlreadyTyped() {
	defer close(t.done)
	typed := ""
	for range t.wake {
		t.mu.Lock()
		target, finished := t.target, t.finished
		t.mu.Unlock()

		if strings.HasPrefix(target, typed) {
			if newPart := target[len(typed):]; newPart != "" {
				t.keyboard.typeText(newPart)
				typed = target
			}
		} else {
			t.mu.Lock()
			t.textChangedAfterTypingIt = true
			t.mu.Unlock()
		}

		if finished {
			return
		}
	}
}
