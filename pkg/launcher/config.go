package launcher

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Config struct {
	Username      string `json:"username"`
	ShowSnapshots bool   `json:"show_snapshots"`
	LastVersion   string `json:"last_version"`
	DebugMode     bool   `json:"debug_mode"`
}

func configPath() string {
	// Рядом с папкой .minecraft
	abs, _ := filepath.Abs("./launcher_config.json")
	return abs
}

func LoadConfig() *Config {
	cfg := &Config{
		Username:      "Dmitry",
		ShowSnapshots: false,
		LastVersion:   "",
		DebugMode:     false,
	}

	data, err := os.ReadFile(configPath())
	if err != nil {
		return cfg // файла нет — возвращаем значения по умолчанию
	}

	_ = json.Unmarshal(data, cfg)
	return cfg
}

func (c *Config) Save() error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), data, 0644)
}
