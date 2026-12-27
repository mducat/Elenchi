package config

import "testing"

// Without passwords, nothing but this machine is served unless somebody asks for it.
func TestAddress(t *testing.T) {
	t.Chdir(t.TempDir()) // no .env
	t.Setenv("ELENCHI_OIDC_ISSUER", "https://id.example")
	t.Setenv("ELENCHI_OIDC_CLIENT_ID", "elenchi")
	t.Setenv("ELENCHI_SESSION_SECRET", "0123456789abcdef0123456789abcdef")
	for _, c := range []struct{ mode, set, want string }{
		{"", "", "127.0.0.1:8080"}, {"dev", "", "127.0.0.1:8080"}, {"oidc", "", ":8080"}, {"dev", ":9000", ":9000"},
	} {
		t.Setenv("ELENCHI_AUTH_MODE", c.mode)
		t.Setenv("ELENCHI_HTTP_ADDR", c.set)
		if got, err := Load(); err != nil || got.HTTPAddr != c.want {
			t.Errorf("%q %q: %q, %v", c.mode, c.set, got.HTTPAddr, err)
		}
	}
}
