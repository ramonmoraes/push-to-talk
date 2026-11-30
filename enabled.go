package main

import (
	"fmt"
	"os"
	"strings"
)

// buildModels is set at build time (`make build MODELS=...` passes
// -ldflags "-X main.buildModels=..."), so a packaged app keeps the choice.
var buildModels string

// modelList is the models this run of the app uses, chosen by the PTT_MODELS
// environment variable (set by `make dev` / `make test` from MODELS), else by
// buildModels, else all of them. Example: PTT_MODELS=nemotron,parakeet.
var modelList = enabledModels(os.Getenv("PTT_MODELS"), buildModels)

func enabledModels(sources ...string) []ModelInfo {
	spec := ""
	for _, s := range sources {
		if strings.TrimSpace(s) != "" {
			spec = s
			break
		}
	}
	if spec == "" || strings.TrimSpace(spec) == "all" {
		return allModels
	}
	want := map[string]bool{}
	for _, id := range strings.Split(spec, ",") {
		want[strings.ToLower(strings.TrimSpace(id))] = true
	}
	var out []ModelInfo
	for _, m := range allModels { // keep priority order
		if want[m.ID] {
			out = append(out, m)
			delete(want, m.ID)
		}
	}
	for id := range want {
		if id != "" {
			fmt.Fprintf(os.Stderr, "push-to-talk: ignoring unknown model %q in %q (known: nemotron, parakeet, whisper)\n", id, spec)
		}
	}
	if len(out) == 0 {
		fmt.Fprintf(os.Stderr, "push-to-talk: no known models in %q; using all\n", spec)
		return allModels
	}
	return out
}

// modelEnabled reports whether id is in this run's model list.
func modelEnabled(id string) bool {
	for _, m := range modelList {
		if m.ID == id {
			return true
		}
	}
	return false
}
