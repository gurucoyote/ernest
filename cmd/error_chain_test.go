package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestWrapPersistenceErrorKeepsBothChains keeps the sentinel usable for the
// HTTP mapping while errors.Is still reaches the database cause underneath.
func TestWrapPersistenceErrorKeepsBothChains(t *testing.T) {
	cause := os.ErrPermission
	wrapped := wrapPersistenceError(cause)

	if !errors.Is(wrapped, errPersistenceFailure) {
		t.Error("wrapped error does not match errPersistenceFailure")
	}
	if !errors.Is(wrapped, cause) {
		t.Error("wrapped error does not reach the underlying cause")
	}
	if wrapPersistenceError(nil) != nil {
		t.Error("wrapPersistenceError(nil) should stay nil")
	}
}

// TestLoadErrorsKeepCause pins the %w chain on the deck loaders: a missing file
// must still answer errors.Is(err, fs.ErrNotExist).
func TestLoadErrorsKeepCause(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.xlsx")
	if _, _, err := (BazaaratXLSXLoader{}).Load(missing); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("xlsx loader error %v does not wrap the missing-file cause", err)
	}

	missingJSON := filepath.Join(t.TempDir(), "nope.json")
	if _, _, err := (GenericJSONDeckLoader{}).Load(missingJSON); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("json loader error %v does not wrap the missing-file cause", err)
	}
}
