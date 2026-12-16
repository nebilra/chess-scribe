package store

import (
	"path/filepath"
	"testing"
)

func TestSettingsPersistAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scribe.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	missing, err := st.Setting("theme")
	if err != nil {
		t.Fatalf("Setting missing: %v", err)
	}
	if missing != "" {
		t.Fatalf("missing setting = %q, want empty", missing)
	}
	if err := st.SetSetting("", "x"); err == nil {
		t.Fatal("SetSetting accepted an empty key")
	}
	if err := st.SetSetting("theme", "gruvbox"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if err := st.SetSetting("theme", "nord"); err != nil {
		t.Fatalf("SetSetting replace: %v", err)
	}
	if got, err := st.Setting("theme"); err != nil || got != "nord" {
		t.Fatalf("Setting = (%q, %v), want nord", got, err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = reopened.Close() }()
	if got, err := reopened.Setting("theme"); err != nil || got != "nord" {
		t.Fatalf("reopened Setting = (%q, %v), want nord", got, err)
	}
}
