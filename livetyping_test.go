package main

import (
	"sync"
	"testing"
)

type fakeTextField struct {
	mu   sync.Mutex
	text []rune
}

func (f *fakeTextField) typeText(text string) {
	f.mu.Lock()
	f.text = append(f.text, []rune(text)...)
	f.mu.Unlock()
}

func (f *fakeTextField) pressBackspace(times int) {
	f.mu.Lock()
	f.text = f.text[:max(0, len(f.text)-times)]
	f.mu.Unlock()
}

func (f *fakeTextField) contents() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.text)
}

func TestWordsAreTypedWhileSpeakingAndTheLastWordWaitsUntilItIsComplete(t *testing.T) {
	field := &fakeTextField{}
	typist := startLiveTypist(field)
	typist.ShowWhileSpeaking("list the fi")
	typist.FinishWith("list the files")
	typist.WaitUntilEverythingIsTyped()
	if got := field.contents(); got != "list the files" {
		t.Fatalf("typed %q", got)
	}
}

func TestOnlyCompleteWordsAreShownWhileSpeaking(t *testing.T) {
	cases := map[string]string{
		"":              "",
		"hel":           "",
		"hello wor":     "hello ",
		"hello world, ": "hello world, ",
	}
	for textSoFar, want := range cases {
		if got := onlyCompleteWords(textSoFar); got != want {
			t.Errorf("onlyCompleteWords(%q) = %q, want %q", textSoFar, got, want)
		}
	}
}

func TestWhenTheModelRewritesEarlierTextOnlyTheChangedTailIsRetyped(t *testing.T) {
	field := &fakeTextField{}
	typist := startLiveTypist(field)
	typist.ShowWhileSpeaking("Hola que ")
	typist.FinishWith("Olá, que tal")
	typist.WaitUntilEverythingIsTyped()
	if got := field.contents(); got != "Olá, que tal" {
		t.Fatalf("typed %q", got)
	}
}

func TestAccentsAndPortugueseCharactersAreTypedIntact(t *testing.T) {
	field := &fakeTextField{}
	typist := startLiveTypist(field)
	typist.ShowWhileSpeaking("ação não ")
	typist.ShowWhileSpeaking("ação não é ")
	typist.FinishWith("ação não é possível")
	typist.WaitUntilEverythingIsTyped()
	if got := field.contents(); got != "ação não é possível" {
		t.Fatalf("typed %q", got)
	}
}

func TestNothingIsTypedAfterTheFinalText(t *testing.T) {
	field := &fakeTextField{}
	typist := startLiveTypist(field)
	typist.FinishWith("done")
	typist.WaitUntilEverythingIsTyped()
	typist.ShowWhileSpeaking("done and more ")
	if got := field.contents(); got != "done" {
		t.Fatalf("typed %q", got)
	}
}
