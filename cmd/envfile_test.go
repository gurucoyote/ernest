package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLoadEnvFileReadsWhatItShould pins the parser of the admin .env file: the
// known keys land in the environment with their quotes removed, everything
// else is ignored, and a malformed line does not stop the file.
func TestLoadEnvFileReadsWhatItShould(t *testing.T) {
	for _, key := range []string{"ERNEST_ADMIN_USER", "ERNEST_ADMIN_PASSWORD_HASH"} {
		os.Unsetenv(key)
	}
	t.Cleanup(func() {
		os.Unsetenv("ERNEST_ADMIN_USER")
		os.Unsetenv("ERNEST_ADMIN_PASSWORD_HASH")
	})

	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := strings.Join([]string{
		"# comment line",
		"",
		`ERNEST_ADMIN_USER="admin"`,
		`ERNEST_ADMIN_PASSWORD_HASH='kk1$sha256$1$aa$bb'`,
		"UNKNOWN_KEY=ignored",
		"ERNEST_ADMIN_USER=\"unterminated",
		"no equals sign here",
		"ERNEST_ADMIN_USER=",
	}, "\n")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	loadEnvFile(path)

	if got := os.Getenv("ERNEST_ADMIN_USER"); got != "" {
		t.Errorf("ERNEST_ADMIN_USER = %q, want the empty last value", got)
	}
	if got := os.Getenv("ERNEST_ADMIN_PASSWORD_HASH"); got != "kk1$sha256$1$aa$bb" {
		t.Errorf("ERNEST_ADMIN_PASSWORD_HASH = %q, want the unquoted value", got)
	}
	if got := os.Getenv("UNKNOWN_KEY"); got != "" {
		t.Errorf("UNKNOWN_KEY was set to %q, want it ignored", got)
	}
}

// TestLoadEnvFileKeepsUnequalQuotesSeparate covers the two-character case: a
// value that is exactly `""` must end up empty, not as two quote characters.
func TestLoadEnvFileKeepsUnequalQuotesSeparate(t *testing.T) {
	os.Unsetenv("ERNEST_ADMIN_USER")
	t.Cleanup(func() { os.Unsetenv("ERNEST_ADMIN_USER") })

	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte(`ERNEST_ADMIN_USER=""`+"\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	loadEnvFile(path)

	if got := os.Getenv("ERNEST_ADMIN_USER"); got != "" {
		t.Errorf("ERNEST_ADMIN_USER = %q, want empty (the quotes must be stripped, not kept)", got)
	}
}

// TestLoadEnvFileWithAQuoteOnOneSideKeepsTheText pins that only a matching pair
// is removed: a stray quote stays part of the value instead of eating a
// character.
func TestLoadEnvFileWithAQuoteOnOneSideKeepsTheText(t *testing.T) {
	os.Unsetenv("ERNEST_ADMIN_USER")
	t.Cleanup(func() { os.Unsetenv("ERNEST_ADMIN_USER") })

	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte(`ERNEST_ADMIN_USER="admin`+"\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	loadEnvFile(path)

	if got := os.Getenv("ERNEST_ADMIN_USER"); got != `"admin` {
		t.Errorf("ERNEST_ADMIN_USER = %q, want the quote kept", got)
	}
}
