package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseEnvLine(t *testing.T) {
	cases := map[string][2]string{
		"A=1":                {"A", "1"},
		"export B = two":     {"B", "two"},
		`C="quoted # value"`: {"C", "quoted # value"},
		"D=x # comment":      {"D", "x"},
		"E=\r":               {"E", ""},
	}
	for in, want := range cases {
		k, v, ok := parseEnvLine(in)
		if !ok || k != want[0] || v != want[1] {
			t.Errorf("%q -> %q=%q (%v), want %q=%q", in, k, v, ok, want[0], want[1])
		}
	}
	for _, in := range []string{"", "# comment", "novalue"} {
		if _, _, ok := parseEnvLine(in); ok {
			t.Errorf("%q should be skipped", in)
		}
	}
}

func TestLoadDotEnvFromParentWithoutOverriding(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "backend")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("ELENCHI_T1=fromfile\nELENCHI_T2=fromfile\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ELENCHI_T2", "fromenv")
	t.Chdir(sub)
	if p := loadDotEnv(); p == "" {
		t.Fatal(".env in parent directory not found")
	}
	defer os.Unsetenv("ELENCHI_T1")
	if os.Getenv("ELENCHI_T1") != "fromfile" || os.Getenv("ELENCHI_T2") != "fromenv" {
		t.Fatalf("T1=%q T2=%q", os.Getenv("ELENCHI_T1"), os.Getenv("ELENCHI_T2"))
	}
}
