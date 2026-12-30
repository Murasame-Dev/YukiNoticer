package server

import (
	"bytes"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

func NewSPAHandler(webDir string) http.Handler {
	return NewSPAHandlerWithFS(webDir, "", nil)
}

// ResolveWebUIMode returns the active WebUI mode: "disk", "proxy", "embedded", or "none".
func ResolveWebUIMode(webDir, webProxy string, embedded fs.FS) string {
	if strings.TrimSpace(webDir) != "" {
		if absDir, err := filepath.Abs(webDir); err == nil {
			if fi, err := os.Stat(filepath.Join(absDir, "index.html")); err == nil && !fi.IsDir() {
				return "disk"
			}
		}
	}
	if strings.TrimSpace(webProxy) != "" {
		if u, err := url.Parse(strings.TrimSpace(webProxy)); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			return "proxy"
		}
	}
	if embedded != nil {
		if f, err := embedded.Open("index.html"); err == nil {
			_ = f.Close()
			return "embedded"
		}
	}
	return "none"
}

func NewSPAHandlerWithFS(webDir, webProxy string, embedded fs.FS) http.Handler {
	mode := ResolveWebUIMode(webDir, webProxy, embedded)

	var proxy *httputil.ReverseProxy
	if mode == "proxy" {
		if target, err := url.Parse(strings.TrimSpace(webProxy)); err == nil {
			proxy = httputil.NewSingleHostReverseProxy(target)
		}
	}

	var absDir string
	if mode == "disk" {
		absDir, _ = filepath.Abs(webDir)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/onebot/") || strings.HasPrefix(p, "/webhook/") || p == "/metrics" || p == "/healthz" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"detail":"Not Found"}`))
			return
		}

		switch mode {
		case "disk":
			serveDiskSPA(w, r, absDir)
		case "proxy":
			if proxy != nil {
				proxy.ServeHTTP(w, r)
				return
			}
			writeDevPlaceholder(w)
		case "embedded":
			serveEmbeddedSPA(w, r, embedded)
		default:
			writeDevPlaceholder(w)
		}
	})
}

func serveDiskSPA(w http.ResponseWriter, r *http.Request, absDir string) {
	reqPath := strings.TrimPrefix(filepath.Clean("/"+r.URL.Path), string(filepath.Separator))
	if reqPath != "" && reqPath != "." {
		candidate := filepath.Join(absDir, reqPath)
		if strings.HasPrefix(candidate, absDir) {
			if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
				setStaticCacheHeader(w, r.URL.Path)
				if ct := mime.TypeByExtension(filepath.Ext(candidate)); ct != "" {
					w.Header().Set("Content-Type", ct)
				}
				http.ServeFile(w, r, candidate)
				return
			}
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, filepath.Join(absDir, "index.html"))
}

func serveEmbeddedSPA(w http.ResponseWriter, r *http.Request, fsys fs.FS) {
	clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if clean != "" && clean != "." {
		if f, err := fsys.Open(clean); err == nil {
			info, statErr := f.Stat()
			if statErr == nil && !info.IsDir() {
				data, readErr := io.ReadAll(f)
				_ = f.Close()
				if readErr == nil {
					setStaticCacheHeader(w, "/"+clean)
					if ct := mime.TypeByExtension(path.Ext(clean)); ct != "" {
						w.Header().Set("Content-Type", ct)
					}
					// The reproducible archive has no meaningful file timestamps.
					http.ServeContent(w, r, clean, time.Time{}, bytes.NewReader(data))
					return
				}
			} else {
				_ = f.Close()
			}
		}
	}

	if strings.HasPrefix(clean, "assets/") {
		http.NotFound(w, r)
		return
	}
	indexBytes, err := fs.ReadFile(fsys, "index.html")
	if err != nil {
		writeDevPlaceholder(w)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(indexBytes))
}

func setStaticCacheHeader(w http.ResponseWriter, urlPath string) {
	if urlPath == "/index.html" {
		w.Header().Set("Cache-Control", "no-cache")
	} else if strings.HasPrefix(urlPath, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
}

func writeDevPlaceholder(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><title>YukiNoticer</title>
<style>body{font-family:system-ui,sans-serif;max-width:600px;margin:12vh auto;padding:0 24px;line-height:1.6;color:#171717}code{background:#f4f4f5;padding:2px 6px;border-radius:4px}</style>
</head>
<body>
<h1>YukiNoticer API Running</h1>
<p>WebUI bundle is not built or embedded yet.</p>
<p>Use <code>go run .</code> with the bundled WebUI, or specify <code>--web-dir</code> or <code>--web-proxy</code>.</p>
</body>
</html>`))
}
