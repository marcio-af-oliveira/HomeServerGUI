package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// Config represents the application configuration.
type Config struct {
	Version  string         `json:"version"`
	Server   ServerConfig   `json:"server"`
	Auth     AuthConfig     `json:"auth"`
	UI       UIConfig       `json:"ui"`
	Packages PackagesConfig `json:"packages"`
	Docker   DockerConfig   `json:"docker"`
	Features FeaturesConfig `json:"features"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Host         string `json:"host"`
	Port         string `json:"port"`
	ReadTimeout  int    `json:"read_timeout"`
	WriteTimeout int    `json:"write_timeout"`
	IdleTimeout  int    `json:"idle_timeout"`
}

// UnmarshalJSON accepts port as either a string or a number.
func (s *ServerConfig) UnmarshalJSON(data []byte) error {
	type rawServerConfig struct {
		Host         string          `json:"host"`
		Port         json.RawMessage `json:"port"`
		ReadTimeout  int             `json:"read_timeout"`
		WriteTimeout int             `json:"write_timeout"`
		IdleTimeout  int             `json:"idle_timeout"`
	}

	var raw rawServerConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	port, err := decodeStringOrNumber(raw.Port)
	if err != nil {
		return fmt.Errorf("invalid server.port: %w", err)
	}

	s.Host = raw.Host
	s.Port = port
	s.ReadTimeout = raw.ReadTimeout
	s.WriteTimeout = raw.WriteTimeout
	s.IdleTimeout = raw.IdleTimeout
	return nil
}

// AuthConfig holds authentication settings.
type AuthConfig struct {
	SessionTimeout int    `json:"session_timeout"`
	RequireSudo    bool   `json:"require_sudo"`
	DefaultPort    string `json:"default_port"`
	SessionCookieName string `json:"session_cookie_name"`
}

// UnmarshalJSON accepts default_port as either a string or a number.
func (a *AuthConfig) UnmarshalJSON(data []byte) error {
	type rawAuthConfig struct {
		SessionTimeout int             `json:"session_timeout"`
		RequireSudo    bool            `json:"require_sudo"`
		DefaultPort    json.RawMessage `json:"default_port"`
			SessionCookieName string      `json:"session_cookie_name"`
	}

	var raw rawAuthConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	defaultPort, err := decodeStringOrNumber(raw.DefaultPort)
	if err != nil {
		return fmt.Errorf("invalid auth.default_port: %w", err)
	}

	a.SessionTimeout = raw.SessionTimeout
	a.RequireSudo = raw.RequireSudo
	a.DefaultPort = defaultPort
		a.SessionCookieName = raw.SessionCookieName
	return nil
}

func decodeStringOrNumber(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}

	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, nil
	}

	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		return n.String(), nil
	}

	var i int64
	if err := json.Unmarshal(raw, &i); err == nil {
		return strconv.FormatInt(i, 10), nil
	}

	return "", fmt.Errorf("expected string or number")
}

// UIConfig holds UI customization settings.
type UIConfig struct {
	Title       string `json:"title"`
	AccentColor string `json:"accent_color"`
	DarkMode    bool   `json:"dark_mode"`
}

// PackagesConfig holds the background package-update check settings.
type PackagesConfig struct {
	// CheckIntervalMinutes is how often the package lists are refreshed in the
	// background. 0 disables the check.
	CheckIntervalMinutes int `json:"check_interval_minutes"`
}

// DockerConfig holds Docker integration settings.
type DockerConfig struct {
	Enabled bool   `json:"enabled"`
	Host    string `json:"host"`
}

// FeaturesConfig holds feature toggle settings.
type FeaturesConfig struct {
	Metrics  bool `json:"metrics"`
	Packages bool `json:"packages"`
	Files    bool `json:"files"`
	Disks    bool `json:"disks"`
	Users    bool `json:"users"`
	Docker   bool `json:"docker"`
	Terminal bool `json:"terminal"`
}

// DefaultConfig returns a configuration with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		Version: "1.0.0",
		Server: ServerConfig{
			Host:         "0.0.0.0",
			Port:         "4500",
			ReadTimeout:  30,
			WriteTimeout: 30,
			IdleTimeout:  120,
		},
		Auth: AuthConfig{
			SessionTimeout: 86400,
			RequireSudo:    true,
			DefaultPort:    "4500",
			SessionCookieName: "",
		},
		UI: UIConfig{
			Title:       "HomeServerUI",
			AccentColor: "#3b82f6",
			DarkMode:    true,
		},
		Packages: PackagesConfig{CheckIntervalMinutes: 360},
		Docker: DockerConfig{
			Enabled: true,
			Host:    "unix:///var/run/docker.sock",
		},
		Features: FeaturesConfig{
			Metrics:  true,
			Packages: true,
			Files:    true,
			Disks:    true,
			Users:    true,
			Docker:   true,
			Terminal: true,
		},
	}
}

// Load reads a JSON config file. If it does not exist, defaults are returned.
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}

	if len(data) == 0 {
		return cfg, nil
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// Save writes the config as pretty JSON to disk.
func (c *Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}
