package app

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"party/internal/config"
	"party/internal/httpserver"
	"party/internal/room"
)

// NewServer wires the application dependencies and HTTP routes.
func NewServer(cfg config.Config) (*http.Server, error) {
	mediaDir, err := filepath.Abs(cfg.MediaDir)
	if err != nil {
		return nil, fmt.Errorf("resolve media directory: %w", err)
	}

	game, err := room.NewGame(mediaDir, cfg.Port)
	if err != nil {
		return nil, err
	}
	go game.Run()

	staticDir, err := resolveStaticDir(cfg.StaticDir)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(os.DirFS(staticDir)))
	game.RegisterRoutes(mux)
	return httpserver.New(":"+cfg.Port, mux), nil
}

func resolveStaticDir(configuredPath string) (string, error) {
	candidates := []string{configuredPath}
	if executable, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(executable), configuredPath))
	}

	for _, candidate := range candidates {
		absolutePath, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		indexFile := filepath.Join(absolutePath, "index.html")
		if info, err := os.Stat(indexFile); err == nil && !info.IsDir() {
			return absolutePath, nil
		}
	}
	return "", fmt.Errorf("static files not found; set STATIC_DIR to a directory containing index.html")
}
