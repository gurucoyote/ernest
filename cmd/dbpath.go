package cmd

import (
	"os"
	"path/filepath"
)

// defaultDBPath answers where the room database lives when the caller names no
// path. ERNEST_DB_PATH wins, because the container pins it to the mounted
// volume; otherwise the per-user data directory is used.
//
// The old default was /app/.ernest/ernest.sqlite, which does not exist on a
// laptop: Init failed, the CLI fell back to memory, and every draw was
// forgotten without a word. A per-user file makes the history survive.
func defaultDBPath() string {
	if p := os.Getenv("ERNEST_DB_PATH"); p != "" {
		return p
	}

	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home := os.Getenv("HOME")
		if home == "" {
			return "ernest.sqlite"
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "ernest", "ernest.sqlite")
}
