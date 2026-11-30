package main

import (
	"sync"
	"testing"
	"time"
)

const longestWaitForTheTypist = 2 * time.Second

type fakeTextField struct {
	mu         sync.Mutex
	text       string
	keystrokes int
}

func (f *fakeTextField) typeText(text string) {
	f.mu.Lock()
	f.text += text
	f.keystrokes++
	f.mu.Unlock()
}

func (f *fakeTextField) contents() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.text
}

func TestFinishedPhrasesAreTypedAsTheyArriveAndTheRestOnRelease(t *testing.T) {
	field := &fakeTextField{}
	typist := startAppendOnlyTypist(field)
	typist.TypeFinishedPhrases("Oi, tudo bem?")
	typist.TypeFinishedPhrases("Oi, tudo bem? Hoje eu vou testar.")
	typist.FinishWith("Oi, tudo bem? Hoje eu vou testar. Até logo.")
	if changed := typist.WaitUntilEverythingIsTyped(); changed {
		t.Fatal("reported a change that did not happen")
	}
	if got := field.contents(); got != "Oi, tudo bem? Hoje eu vou testar. Até logo." {
		t.Fatalf("typed %q", got)
	}
}

func TestTypedTextIsNeverErasedEvenIfTheModelChangesItsMind(t *testing.T) {
	field := &fakeTextField{}
	typist := startAppendOnlyTypist(field)
	typist.TypeFinishedPhrases("Hola que tal.")
	waitUntilTyped(t, field, "Hola que tal.")
	typist.FinishWith("Olá, que tal.")
	if changed := typist.WaitUntilEverythingIsTyped(); !changed {
		t.Fatal("did not report that the text changed after typing it")
	}
	if got := field.contents(); got != "Hola que tal." {
		t.Fatalf("typed %q", got)
	}
}

func TestNothingIsTypedAfterTheFinalText(t *testing.T) {
	field := &fakeTextField{}
	typist := startAppendOnlyTypist(field)
	typist.FinishWith("done")
	typist.WaitUntilEverythingIsTyped()
	typist.TypeFinishedPhrases("done and more")
	if got := field.contents(); got != "done" {
		t.Fatalf("typed %q", got)
	}
}

func TestAnEmptyDictationTypesNothing(t *testing.T) {
	field := &fakeTextField{}
	typist := startAppendOnlyTypist(field)
	typist.FinishWith("")
	typist.WaitUntilEverythingIsTyped()
	if field.keystrokes != 0 {
		t.Fatalf("sent %d keystrokes", field.keystrokes)
	}
}

func waitUntilTyped(t *testing.T, field *fakeTextField, want string) {
	t.Helper()
	deadline := time.Now().Add(longestWaitForTheTypist)
	for field.contents() != want {
		if time.Now().After(deadline) {
			t.Fatalf("typed %q, want %q", field.contents(), want)
		}
		time.Sleep(time.Millisecond)
	}
}
