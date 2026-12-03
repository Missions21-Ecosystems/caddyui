package main

import (
	"caddyui/internal/caddy"
	"caddyui/internal/persist"
	"caddyui/internal/web"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

func main() {
	// Load .env if present (ignored if not found).
	_ = godotenv.Load()

	caddyURL := getenv("CADDY_ADMIN_URL", "http://localhost:2019")
	listenAddr := getenv("LISTEN_ADDR", ":8080")
	username := getenv("UI_USERNAME", "admin")
	password := getenv("UI_PASSWORD", "changeme")
	basePath := strings.TrimRight(getenv("BASE_PATH", ""), "/")
	if basePath != "" && !strings.HasPrefix(basePath, "/") {
		basePath = "/" + basePath
	}

	caddyClient := caddy.New(caddyURL)

	// PERSIST_PATH: when set, every config change made through the UI is also
	// written there as JSON. Point Caddy's --config at the same file so the
	// config survives a Caddy restart or host reboot. Empty = off.
	store := persist.New(os.Getenv("PERSIST_PATH"))
	if store.Enabled() {
		fmt.Printf("Persisting config changes to %s\n", store.Path())
	} else {
		fmt.Println("PERSIST_PATH not set: config changes live only in Caddy's memory and are lost when Caddy restarts")
	}

	router := web.NewRouter(caddyClient, store, username, password, basePath)

	fmt.Printf("Caddy UI listening on %s  →  Caddy admin: %s\n", listenAddr, caddyURL)
	if err := http.ListenAndServe(listenAddr, router); err != nil {
		log.Fatal(err)
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
