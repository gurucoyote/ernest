package cmd

import (
	"path/filepath"
	"testing"
)

// TestDefaultDBPath_EnvWins keeps the container's explicit path authoritative:
// the image pins ERNEST_DB_PATH to the mounted volume.
func TestDefaultDBPath_EnvWins(t *testing.T) {
	t.Setenv("ERNEST_DB_PATH", "/mnt/vol/ernest.sqlite")
	t.Setenv("XDG_DATA_HOME", "/tmp/xdg")
	t.Setenv("HOME", "/home/probe")

	if got := defaultDBPath(); got != "/mnt/vol/ernest.sqlite" {
		t.Errorf("defaultDBPath = %q, want the env path", got)
	}
}

// TestDefaultDBPath_UsesXDGDataHome is the laptop case: a real file under the
// user's data directory, so a draw survives the next call.
func TestDefaultDBPath_UsesXDGDataHome(t *testing.T) {
	t.Setenv("ERNEST_DB_PATH", "")
	t.Setenv("XDG_DATA_HOME", "/home/probe/.local/share")
	t.Setenv("HOME", "/home/probe")

	want := filepath.Join("/home/probe/.local/share", "ernest", "ernest.sqlite")
	if got := defaultDBPath(); got != want {
		t.Errorf("defaultDBPath = %q, want %q", got, want)
	}
}

// TestDefaultDBPath_FallsBackToHome covers a run without XDG set at all.
func TestDefaultDBPath_FallsBackToHome(t *testing.T) {
	t.Setenv("ERNEST_DB_PATH", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "/home/probe")

	want := filepath.Join("/home/probe", ".local", "share", "ernest", "ernest.sqlite")
	if got := defaultDBPath(); got != want {
		t.Errorf("defaultDBPath = %q, want %q", got, want)
	}
}

// TestDefaultDBPath_RelativeAsLastResort keeps the CLI usable in a stripped
// environment (no HOME), instead of writing to an empty path.
func TestDefaultDBPath_RelativeAsLastResort(t *testing.T) {
	t.Setenv("ERNEST_DB_PATH", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "")

	if got := defaultDBPath(); got != "ernest.sqlite" {
		t.Errorf("defaultDBPath = %q, want a relative fallback", got)
	}
}
