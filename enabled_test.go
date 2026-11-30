package main

import "testing"

func TestEnabledModels(t *testing.T) {
	ids := func(ms []ModelInfo) (out []string) {
		for _, m := range ms {
			out = append(out, m.ID)
		}
		return
	}
	cases := []struct {
		env, build string
		want       []string
	}{
		{"", "", []string{"nemotron", "parakeet", "whisper"}},
		{"all", "", []string{"nemotron", "parakeet", "whisper"}},
		{"whisper, Nemotron", "", []string{"nemotron", "whisper"}}, // priority order, case-insensitive
		{"", "parakeet", []string{"parakeet"}},                     // build-time default
		{"whisper", "parakeet", []string{"whisper"}},               // environment wins
		{"bogus", "", []string{"nemotron", "parakeet", "whisper"}}, // nothing valid: fall back to all
	}
	for _, c := range cases {
		got := ids(enabledModels(c.env, c.build))
		if len(got) != len(c.want) {
			t.Errorf("env=%q build=%q: got %v, want %v", c.env, c.build, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("env=%q build=%q: got %v, want %v", c.env, c.build, got, c.want)
			}
		}
	}
}
