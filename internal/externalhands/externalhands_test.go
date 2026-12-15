package externalhands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidatePublicURLRejectsPrivate(t *testing.T) {
	for _, raw := range []string{
		"http://127.0.0.1/admin", "http://10.0.0.5/", "http://192.168.1.1/",
		"http://[::1]/", "http://localhost:8788/mcp", "file:///etc/passwd",
		"https://user:pass@example.com/", "http://metadata.google.internal/",
	} {
		if _, err := ValidatePublicURL(raw); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	if _, err := ValidatePublicURL("https://example.com/page"); err != nil {
		t.Fatal(err)
	}
}

func TestInspectFileInsideAndEscape(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "a.txt")
	os.WriteFile(inside, []byte("hola"), 0o644)
	out, err := InspectFile(root, inside)
	if err != nil || out["sha256"] == nil || out["path"] != "a.txt" {
		t.Fatalf("inspect: %v %v", out, err)
	}
	outside := filepath.Join(t.TempDir(), "secret.txt")
	os.WriteFile(outside, []byte("x"), 0o644)
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(outside, link); err == nil {
		if _, err := InspectFile(root, link); err == nil {
			t.Fatal("symlink escape accepted")
		}
	}
	if !strings.Contains(Capabilities()["note"].(string), "0 tokens") {
		t.Fatal("capabilities note")
	}
}
