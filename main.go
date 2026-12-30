package main

import "yukinoticer/internal/app"

// Keep main.* linker flags compatible with existing release builds.
var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

func main() {
	app.Main(version, commit, buildDate)
}
