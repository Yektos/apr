//go:build windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Ayarlar yalnızca program klasöründeki apr_ayarlar.json dosyasına yazılır.
type Settings struct {
	BlockSize     int      `json:"blok_boyutu"`
	RefreshPeriod int      `json:"yenileme_periyodu"`
	Threshold     float64  `json:"esik"`
	HeavyIter     int      `json:"agir_dongu"`
	AutoOff       bool     `json:"otomatik_kapatma"`
	Games         []string `json:"oyunlar"`
}

var settings = Settings{BlockSize: 16, RefreshPeriod: 30, Threshold: 0.02, HeavyIter: 12, AutoOff: true}

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func settingsPath() string { return filepath.Join(exeDir(), "apr_ayarlar.json") }

func loadSettings() {
	b, err := os.ReadFile(settingsPath())
	if err != nil {
		return
	}
	var s Settings
	if json.Unmarshal(b, &s) == nil {
		if s.BlockSize == 8 || s.BlockSize == 16 || s.BlockSize == 32 {
			settings.BlockSize = s.BlockSize
		}
		if s.RefreshPeriod >= 1 && s.RefreshPeriod <= 600 {
			settings.RefreshPeriod = s.RefreshPeriod
		}
		if s.Threshold >= 0 && s.Threshold <= 1 {
			settings.Threshold = s.Threshold
		}
		if s.HeavyIter >= 1 && s.HeavyIter <= 64 {
			settings.HeavyIter = s.HeavyIter
		}
		settings.AutoOff = s.AutoOff
		settings.Games = s.Games
	}
}

func saveSettings() error {
	b, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(settingsPath(), b, 0o644)
}
