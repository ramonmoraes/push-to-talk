package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const (
	settingsDirName                           = "Push to Talk"
	settingsFileName                          = "settings.json"
	settingsReadableOnlyByUserBecauseOfTokens = 0o600
	settingsDirPermissions                    = 0o755
)

type savedSettings struct {
	TalkKeyModel  string         `json:"talkKeyModel"`
	WebhookHotkey string         `json:"webhookHotkey,omitempty"`
	Webhook       *WebhookConfig `json:"webhook,omitempty"`
}

var settingsFileMu sync.Mutex

func settingsPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = os.TempDir()
	}
	return filepath.Join(configDir, settingsDirName, settingsFileName)
}

func loadSettings() savedSettings {
	settingsFileMu.Lock()
	defer settingsFileMu.Unlock()
	return loadSettingsLocked()
}

func loadSettingsLocked() savedSettings {
	var settings savedSettings
	if data, err := os.ReadFile(settingsPath()); err == nil {
		_ = json.Unmarshal(data, &settings)
	}
	return settings
}

func changeSettings(change func(*savedSettings)) error {
	settingsFileMu.Lock()
	defer settingsFileMu.Unlock()
	settings := loadSettingsLocked()
	change(&settings)
	return saveSettingsLocked(settings)
}

func saveSettingsLocked(settings savedSettings) error {
	if err := os.MkdirAll(filepath.Dir(settingsPath()), settingsDirPermissions); err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(settingsPath(), data, settingsReadableOnlyByUserBecauseOfTokens); err != nil {
		return err
	}
	return os.Chmod(settingsPath(), settingsReadableOnlyByUserBecauseOfTokens)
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
