package main

import (
	"fmt"
	"os"
	"strings"
)

const (
	envEnabledModels = "PTT_MODELS"
	allModelsKeyword = "all"
)

var modelsChosenAtBuildTime string

var enabledModelList = chooseModels(os.Getenv(envEnabledModels), modelsChosenAtBuildTime)

func chooseModels(specsInPriorityOrder ...string) []ModelInfo {
	spec := firstNonBlank(specsInPriorityOrder...)
	if spec == "" || spec == allModelsKeyword {
		return modelsInLoadingPriority
	}
	requested := map[string]bool{}
	for _, id := range strings.Split(spec, ",") {
		requested[strings.ToLower(strings.TrimSpace(id))] = true
	}
	var chosen []ModelInfo
	for _, model := range modelsInLoadingPriority {
		if requested[model.ID] {
			chosen = append(chosen, model)
			delete(requested, model.ID)
		}
	}
	for unknown := range requested {
		if unknown != "" {
			fmt.Fprintf(os.Stderr, "push-to-talk: ignoring unknown model %q in %q (known: nemotron, parakeet, whisper)\n", unknown, spec)
		}
	}
	if len(chosen) == 0 {
		fmt.Fprintf(os.Stderr, "push-to-talk: no known models in %q; using all\n", spec)
		return modelsInLoadingPriority
	}
	return chosen
}

func firstNonBlank(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func modelEnabled(id string) bool {
	for _, model := range enabledModelList {
		if model.ID == id {
			return true
		}
	}
	return false
}
