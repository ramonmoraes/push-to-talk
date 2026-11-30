package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	settingsDirName  = "Push to Talk"
	settingsFileName = "settings.json"
)

type savedSettings struct {
	TalkKeyModel string `json:"talkKeyModel"`
}

func settingsPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = os.TempDir()
	}
	return filepath.Join(configDir, settingsDirName, settingsFileName)
}

func loadSettings() savedSettings {
	var settings savedSettings
	if data, err := os.ReadFile(settingsPath()); err == nil {
		_ = json.Unmarshal(data, &settings)
	}
	return settings
}

func saveSettings(settings savedSettings) error {
	if err := os.MkdirAll(filepath.Dir(settingsPath()), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(settingsPath(), data, 0o644)
}

func installedModels(modelsDir string) []ModelInfo {
	var installed []ModelInfo
	for _, model := range enabledModelList {
		if _, err := os.Stat(filepath.Join(modelsDir, modelDirectoryName[model.ID])); err == nil {
			installed = append(installed, model)
		}
	}
	return installed
}

func chooseTalkKeyModel(saved string, installed []ModelInfo) string {
	for _, wanted := range []string{saved, preferredTalkKeyModel} {
		for _, model := range installed {
			if model.ID == wanted {
				return model.ID
			}
		}
	}
	if len(installed) > 0 {
		return installed[0].ID
	}
	return enabledModelList[0].ID
}
