package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	port := getEnv("FRONTEND_PORT", "3000")

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Serve static asset if it exists, otherwise fall back to SPA index
		cleaned := filepath.Clean(r.URL.Path)
		target := filepath.Join("frontend", strings.TrimPrefix(cleaned, "/"))
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			http.ServeFile(w, r, target)
			return
		}
		http.ServeFile(w, r, "./frontend/index.html")
	})

	addr := ":" + port
	log.Printf("🖥️  Frontend served at %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
