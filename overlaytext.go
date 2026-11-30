package main

const (
	overlayShowsAtMostThisManyCharacters = 280
	ellipsis                             = "…"
)

func lastPartThatFitsTheOverlay(committed, guess string) (committedShown, guessShown string) {
	committedRunes, guessRunes := []rune(committed), []rune(guess)
	overflow := len(committedRunes) + len(guessRunes) - overlayShowsAtMostThisManyCharacters
	if overflow <= 0 {
		return committed, guess
	}
	if overflow < len(committedRunes) {
		return ellipsis + string(committedRunes[overflow:]), guess
	}
	return "", ellipsis + string(guessRunes[overflow-len(committedRunes):])
}
