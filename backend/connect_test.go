package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("PORT=9000\nINSTAGRAM_SESSION_ID=old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{"INSTAGRAM_SESSION_ID": "1%3Anew", "INSTAGRAM_CSRF_TOKEN": "a", "INSTAGRAM_DS_USER_ID": "1"}
	if err := saveSettings(path, values); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if want := "PORT=9000\nINSTAGRAM_SESSION_ID=1%3Anew\nINSTAGRAM_CSRF_TOKEN=a\nINSTAGRAM_DS_USER_ID=1\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("file can be read by others: %v", info.Mode())
	}

	t.Setenv("PORT", "1234")
	t.Setenv("INSTAGRAM_SESSION_ID", "")
	loadSettings(path)
	if os.Getenv("PORT") != "1234" || os.Getenv("INSTAGRAM_SESSION_ID") != "1%3Anew" {
		t.Errorf("got PORT %q, session %q", os.Getenv("PORT"), os.Getenv("INSTAGRAM_SESSION_ID"))
	}
}

func TestCleanSession(t *testing.T) {
	for _, pasted := range []string{"1%3Aabc\n", " sessionid=1%3Aabc; ", `"1%3Aabc"`} {
		if got := cleanSession(pasted); got != "1%3Aabc" {
			t.Errorf("cleanSession(%q) = %q", pasted, got)
		}
	}
}
