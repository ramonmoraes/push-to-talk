package main

import (
	"os"
	"path/filepath"
	"testing"
)

func modelsNamed(ids ...string) []ModelInfo {
	var models []ModelInfo
	for _, id := range ids {
		models = append(models, ModelInfo{ID: id})
	}
	return models
}

func TestTheSavedModelIsUsedWhenItIsInstalled(t *testing.T) {
	if got := chooseTalkKeyModel("whisper", modelsNamed("nemotron", "parakeet", "whisper")); got != "whisper" {
		t.Fatalf("got %s", got)
	}
}

func TestParakeetIsTheDefaultWhenNothingIsSaved(t *testing.T) {
	if got := chooseTalkKeyModel("", modelsNamed("nemotron", "parakeet", "whisper")); got != "parakeet" {
		t.Fatalf("got %s", got)
	}
}

func TestASavedModelThatWasDeletedFallsBackToAnInstalledOne(t *testing.T) {
	if got := chooseTalkKeyModel("whisper", modelsNamed("nemotron")); got != "nemotron" {
		t.Fatalf("got %s", got)
	}
}

func TestOnlyModelsWithFilesOnDiskAreListed(t *testing.T) {
	modelsDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(modelsDir, modelDirectoryName["whisper"]), 0o755); err != nil {
		t.Fatal(err)
	}
	installed := installedModels(modelsDir)
	if !modelEnabled("whisper") {
		t.Skip("whisper is not enabled in this build")
	}
	if len(installed) != 1 || installed[0].ID != "whisper" {
		t.Fatalf("got %+v", installed)
	}
}

func TestTheChosenModelSurvivesARestart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := changeSettings(func(settings *savedSettings) { settings.TalkKeyModel = "whisper" }); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings().TalkKeyModel; got != "whisper" {
		t.Fatalf("got %q", got)
	}
}
