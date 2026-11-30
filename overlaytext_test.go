package main

import (
	"strings"
	"testing"
)

func TestShortTextIsShownWhole(t *testing.T) {
	committed, guess := lastPartThatFitsTheOverlay("Hello there.", "how are")
	if committed != "Hello there." || guess != "how are" {
		t.Fatalf("got %q %q", committed, guess)
	}
}

func TestLongDictationKeepsTheNewestWordsAndTheWholeGuess(t *testing.T) {
	long := strings.Repeat("palavra ", 60)
	committed, guess := lastPartThatFitsTheOverlay(long, "ação agora")
	if !strings.HasPrefix(committed, ellipsis) || guess != "ação agora" {
		t.Fatalf("got %q %q", committed, guess)
	}
	if shown := len([]rune(committed)) - len([]rune(ellipsis)) + len([]rune(guess)); shown != overlayShowsAtMostThisManyCharacters {
		t.Fatalf("shows %d characters", shown)
	}
}

func TestAGuessLongerThanTheOverlayShowsItsEnd(t *testing.T) {
	committed, guess := lastPartThatFitsTheOverlay("", strings.Repeat("x", overlayShowsAtMostThisManyCharacters)+"END")
	if committed != "" || !strings.HasSuffix(guess, "END") || !strings.HasPrefix(guess, ellipsis) {
		t.Fatalf("got %q %q", committed, guess)
	}
}
