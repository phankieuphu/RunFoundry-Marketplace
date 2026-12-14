package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/phankieuphu/RunFoundry-Marketplace/internal/marketplace"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:7450", "HTTP listen address")
	registryDir := flag.String("registry", "./registry", "Path to marketplace registry (index.json + workflows/)")
	dataDir := flag.String("data", "./data", "Path to local installed layer & lock file")
	webDir := flag.String("web", "./web/dist", "Path to built Vue frontend (optional)")
	seedDemo := flag.Bool("seed-demo", true, "Seed initial installed & quarantined workflows on first run")
	flag.Parse()

	store, err := marketplace.NewStore(*registryDir, *dataDir, *seedDemo)
	if err != nil {
		slog.Error("failed to initialize marketplace store", "error", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()
	h := marketplace.NewHandler(store, *registryDir)
	h.RegisterRoutes(mux)

	// Serve built frontend SPA if webDir exists.
	if info, err := os.Stat(*webDir); err == nil && info.IsDir() {
		fs := http.FileServer(http.Dir(*webDir))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			target := filepath.Join(*webDir, filepath.Clean(r.URL.Path))
			if st, err := os.Stat(target); err == nil && !st.IsDir() {
				fs.ServeHTTP(w, r)
				return
			}
			http.ServeFile(w, r, filepath.Join(*webDir, "index.html"))
		})
	}

	slog.Info("RunFoundry Marketplace server listening", "addr", *addr, "registry", *registryDir, "data", *dataDir)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		slog.Error("server exited", "error", err)
		os.Exit(1)
	}
}
