package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// loadDotEnv reads the first ".env" found in the working directory or up to three
// parent directories (so it works whether a binary runs from the repo root, from
// backend/, or from an IDE run configuration). Variables already set in the real
// environment always win. Missing file = no-op.
func loadDotEnv() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for i := 0; i < 4; i++ {
		p := filepath.Join(dir, ".env")
		if f, err := os.Open(p); err == nil {
			defer f.Close()
			s := bufio.NewScanner(f)
			for s.Scan() {
				k, v, ok := parseEnvLine(s.Text())
				if !ok {
					continue
				}
				if _, set := os.LookupEnv(k); !set {
					_ = os.Setenv(k, v)
				}
			}
			return p
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func parseEnvLine(line string) (string, string, bool) {
	line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	k, v, ok := strings.Cut(line, "=")
	if !ok {
		return "", "", false
	}
	k, v = strings.TrimSpace(k), strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
		v = v[1 : len(v)-1]
	} else if i := strings.Index(v, " #"); i >= 0 {
		v = strings.TrimSpace(v[:i]) // inline comment on an unquoted value
	}
	return k, v, k != ""
}
