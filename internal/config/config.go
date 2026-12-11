package config

import (
"encoding/json"
"os"
"path/filepath"
)

// Config represents the application configuration.
type Config struct {
Version string `json:"version"`
Server  ServerConfig      `json:"server"`
Auth    AuthConfig        `json:"auth"`
UI      UIConfig          `json:"ui"`
Docker  DockerConfig      `json:"docker"`
Features FeaturesConfig    `json:"features"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
Host         string `json:"host"`
Port         string `json:"port"`
ReadTimeout  int    `json:"read_timeout"`
WriteTimeout int    `json:"write_timeout"`
IdleTimeout  int    `json:"idle_timeout"`
}

// AuthConfig holds authentication settings.
type AuthConfig struct {
SessionTimeout int  `json:"session_timeout"`
RequireSudo    bool `json:"require_sudo"`
DefaultPort  string `json:"default_port"`
}

// UIConfig holds UI customization settings.
type UIConfig struct {
Title       string `json:"title"`
AccentColor string `json:"accent_color"`
DarkMode    bool   `json:"dark_mode"`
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
SessionTimeout: 86400, // 24 hours
RequireSudo:    true,
DefaultPort:  "4500",
},
UI: UIConfig{
Title:       "HomeServerUI",
AccentColor: "#3b82f6",
DarkMode:    true,
},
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
},
}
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
SessionTimeout: 86400, // 24 hours
RequireSudo:    true,
DefaultPort:  "4500",
},
UI: UIConfig{
Title:       "HomeServerUI",
AccentColor: "#3b82f6",
DarkMode:    true,
},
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
},
}
}
