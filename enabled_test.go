package main

import (
	"slices"
	"testing"
)

func TestChooseModels(t *testing.T) {
	everyModel := []string{"nemotron", "parakeet", "whisper"}
	cases := []struct {
		name, fromEnvironment, fromBuild string
		want                             []string
	}{
		{"nothing chosen means all", "", "", everyModel},
		{"all keyword", "all", "", everyModel},
		{"loading priority order and case-insensitive", "whisper, Nemotron", "", []string{"nemotron", "whisper"}},
		{"build-time choice when environment is empty", "", "parakeet", []string{"parakeet"}},
		{"environment overrides build-time choice", "whisper", "parakeet", []string{"whisper"}},
		{"only unknown names falls back to all", "bogus", "", everyModel},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, model := range chooseModels(c.fromEnvironment, c.fromBuild) {
				got = append(got, model.ID)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("chooseModels(%q, %q) = %v, want %v", c.fromEnvironment, c.fromBuild, got, c.want)
			}
		})
	}
}
