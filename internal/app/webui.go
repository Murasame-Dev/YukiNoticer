package app

import (
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Only run package scripts in the checkout that compiled this development
// executable. Never trust a web/package.json beside an installed binary.
func localWebUI(logger *slog.Logger) string {
	_, source, _, ok := runtime.Caller(0)
	if !ok || !filepath.IsAbs(source) {
		return ""
	}
	root, err := os.Stat(filepath.Join(filepath.Dir(source), "..", ".."))
	cwd, cwdErr := os.Stat(".")
	if err != nil || cwdErr != nil || !os.SameFile(root, cwd) {
		return ""
	}

	dist := filepath.Join("web", "dist")
	if info, err := os.Stat(filepath.Join(dist, "index.html")); err == nil && info.Mode().IsRegular() {
		return dist
	}
	for _, file := range []string{"package.json", "pnpm-lock.yaml", "pack.go"} {
		if _, err := os.Stat(filepath.Join("web", file)); err != nil {
			return ""
		}
	}
	pnpm, err := exec.LookPath("pnpm")
	if err != nil {
		logger.Warn("Install Node.js and pnpm to build the WebUI from source")
		return ""
	}
	run := func(args ...string) error {
		cmd := exec.Command(pnpm, args...)
		cmd.Dir = "web"
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
	logger.Info("Building local WebUI for first launch")
	if _, err := os.Stat(filepath.Join("web", "node_modules", "vite", "package.json")); os.IsNotExist(err) {
		if err := run("install", "--frozen-lockfile"); err != nil {
			logger.Warn("WebUI dependency installation failed", "err", err)
			return ""
		}
	}
	if err := run("run", "build"); err != nil {
		logger.Warn("WebUI build failed", "err", err)
		return ""
	}
	// This process was compiled before the archive existed. The next Go
	// compilation will embed it, including in single-file release binaries.
	return dist
}
