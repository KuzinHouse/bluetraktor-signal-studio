package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"net/http"
	"path"
	"strings"
)

//go:embed web/*
var assets embed.FS
var version = func() string {
	h := sha256.New()
	h.Write(page)
	h.Write(raw)
	entries, _ := assets.ReadDir("web")
	for _, e := range entries {
		b, _ := assets.ReadFile("web/" + e.Name())
		h.Write([]byte(e.Name()))
		h.Write(b)
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:12])
}()

func servePWA(w http.ResponseWriter, r *http.Request) bool {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" || strings.Contains(name, "/") {
		return false
	}
	b, err := assets.ReadFile("web/" + name)
	if err != nil {
		return false
	}
	if name == "sw.js" {
		b = bytes.ReplaceAll(b, []byte("__VERSION__"), []byte(version))
	}
	mime := map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".webmanifest": "application/manifest+json", ".png": "image/png", ".wasm": "application/wasm", ".txt": "text/plain; charset=utf-8"}
	w.Header().Set("Content-Type", mime[path.Ext(name)])
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b)
	return true
}
