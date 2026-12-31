package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/coder/websocket"
)

// NewHandler wires the WebSocket endpoint, health check, and built client.
func NewHandler(hub *Hub, webDir string, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		serveWS(hub, w, r, logger)
	})
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"game":      "karambol",
			"status":    "ok",
			"rooms":     hub.RoomCount(),
			"turnMs":    hub.cfg.TurnTimeout.Milliseconds(),
			"graceMs":   hub.cfg.DisconnectGrace.Milliseconds(),
			"updatedAt": time.Now().UTC().Format(time.RFC3339),
		})
	})
	mux.Handle("/", spaHandler(webDir, logger))
	return mux
}

func serveWS(hub *Hub, w http.ResponseWriter, r *http.Request, logger *slog.Logger) {
	opts := &websocket.AcceptOptions{OriginPatterns: hub.cfg.OriginPatterns}
	conn, err := websocket.Accept(w, r, opts)
	if err != nil {
		logger.Warn("websocket accept failed", "err", err)
		return
	}
	conn.SetReadLimit(maxClientMessage)
	client := newClient(hub, conn)
	client.start()
}

// spaHandler serves webDir and falls back to index.html for client-side
// routes, while returning a plain 404 for missing asset files.
func spaHandler(webDir string, logger *slog.Logger) http.Handler {
	root := http.Dir(webDir)
	files := http.FileServer(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		clean := path.Clean("/" + r.URL.Path)
		if clean != "/" {
			if f, err := root.Open(clean); err == nil {
				info, statErr := f.Stat()
				_ = f.Close()
				if statErr == nil && !info.IsDir() {
					files.ServeHTTP(w, r)
					return
				}
			}
			if path.Ext(clean) != "" {
				http.NotFound(w, r)
				return
			}
		}
		indexPath := filepath.Join(webDir, "index.html")
		if _, err := os.Stat(indexPath); err != nil {
			logger.Warn("client bundle missing", "webDir", webDir, "err", err)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("Pixi client bundle not found. Run `npm run build` in client/ or use the Vite dev server."))
			return
		}
		if r.URL.Path != "/" {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}
