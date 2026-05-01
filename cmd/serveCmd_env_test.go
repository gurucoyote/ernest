package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFile_RestrictKeysAndQuotes(t *testing.T) {
	tmp := t.TempDir()
	p := filepath.Join(tmp, ".env")
	content := "# comment\n\n" +
		"ERNEST_ADMIN_USER =  \"admin\"\n" +
		"ERNEST_ADMIN_PASSWORD_HASH='hash123'\n" +
		"SOME_OTHER_KEY=should_be_ignored\n" +
		"BADLINE\n"
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	// Ensure starting state is known.
	os.Unsetenv("ERNEST_ADMIN_USER")
	os.Unsetenv("ERNEST_ADMIN_PASSWORD_HASH")
	os.Unsetenv("SOME_OTHER_KEY")

	loadEnvFile(p)

	if got := os.Getenv("ERNEST_ADMIN_USER"); got != "admin" {
		t.Fatalf("ERNEST_ADMIN_USER = %q, want %q", got, "admin")
	}
	if got := os.Getenv("ERNEST_ADMIN_PASSWORD_HASH"); got != "hash123" {
		t.Fatalf("ERNEST_ADMIN_PASSWORD_HASH = %q, want %q", got, "hash123")
	}
	if got := os.Getenv("SOME_OTHER_KEY"); got != "" {
		t.Fatalf("SOME_OTHER_KEY = %q, want empty", got)
	}
}

func TestLoadEnvFile_ScanError_DoesNotSetAnything(t *testing.T) {
	// bufio.Scanner has a max token size; creating a very long line should make Scan() fail
	// with scanner.Err(). We then verify that no env vars were set.
	tmp := t.TempDir()
	p := filepath.Join(tmp, ".env")

	long := make([]byte, 200000) // intentionally > default scanner limit
	for i := range long {
		long[i] = 'a'
	}
	content := "ERNEST_ADMIN_USER=" + string(long) + "\n"
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	os.Unsetenv("ERNEST_ADMIN_USER")
	os.Unsetenv("ERNEST_ADMIN_PASSWORD_HASH")

	loadEnvFile(p)

	if got := os.Getenv("ERNEST_ADMIN_USER"); got != "" {
		t.Fatalf("ERNEST_ADMIN_USER = %q, want empty because scan failed", got)
	}
}
