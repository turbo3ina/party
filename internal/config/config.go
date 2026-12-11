package config

import "os"

// Config contains runtime settings loaded from the environment.
type Config struct {
	Port      string
	MediaDir  string
	StaticDir string
}

// Load reads optional environment overrides and applies local defaults.
func Load() Config {
	return Config{
		Port:      envOr("PORT", "8080"),
		MediaDir:  envOr("MEDIA_DIR", "mediastorage"),
		StaticDir: envOr("STATIC_DIR", "static"),
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
