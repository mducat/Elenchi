package httpapi

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	migrations "elenchi/db/migrations"
	"elenchi/internal/auth"
	"elenchi/internal/config"
	"elenchi/internal/store"
)

// fakeIdP is a minimal OpenID provider: discovery, JWKS, and a token endpoint that
// checks the PKCE verifier and issues RS256-signed ID tokens.
type fakeIdP struct {
	srv   *httptest.Server
	key   *rsa.PrivateKey
	mu    sync.Mutex
	codes map[string]grant
}

type grant struct{ nonce, challenge, sub, username string }

func newFakeIdP(t *testing.T) *fakeIdP {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIdP{key: key, codes: map[string]grant{}}
	mux := http.NewServeMux()
	f.srv = httptest.NewServer(mux)
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": f.srv.URL, "authorization_endpoint": f.srv.URL + "/authorize", "token_endpoint": f.srv.URL + "/token",
			"jwks_uri": f.srv.URL + "/jwks", "id_token_signing_alg_values_supported": []string{"RS256"},
			"response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		b64 := base64.RawURLEncoding.EncodeToString
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "kid": "k1", "alg": "RS256", "use": "sig",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		g, ok := f.codes[r.Form.Get("code")]
		delete(f.codes, r.Form.Get("code")) // codes are single-use
		f.mu.Unlock()
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "at", "token_type": "Bearer", "expires_in": 300,
			"id_token": f.sign(map[string]any{
				"iss": f.srv.URL, "sub": g.sub, "aud": "elenchi-web", "nonce": g.nonce,
				"iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(), "preferred_username": g.username,
			}),
		})
	})
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIdP) sign(claims map[string]any) string {
	enc := func(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
	in := enc(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"}) + "." + enc(claims)
	h := sha256.Sum256([]byte(in))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, h[:])
	return in + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// authorize simulates the user signing in at the IdP for the given authorize URL.
func (f *fakeIdP) authorize(t *testing.T, location, sub, username string) (code, state string) {
	u, err := url.Parse(location)
	if err != nil || !strings.HasPrefix(location, f.srv.URL+"/authorize") {
		t.Fatalf("login did not redirect to the IdP: %q", location)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("nonce") == "" {
		t.Fatalf("authorize request lacks PKCE or nonce: %v", q)
	}
	if q.Get("redirect_uri") != "http://app.test/api/v1/auth/callback" {
		t.Fatalf("redirect_uri = %q", q.Get("redirect_uri"))
	}
	code = auth.RandomToken()
	f.mu.Lock()
	f.codes[code] = grant{nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), sub: sub, username: username}
	f.mu.Unlock()
	return code, q.Get("state")
}

func testServer(t *testing.T) (*Server, http.Handler, *fakeIdP) {
	dbURL := os.Getenv("ELENCHI_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("set ELENCHI_TEST_DATABASE_URL to run database-backed tests")
	}
	ctx := context.Background()
	if _, err := migrations.Apply(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(ctx, oneConnection(dbURL), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	idp := newFakeIdP(t)
	cfg := config.Config{
		AuthMode: "oidc", PublicURL: "http://app.test", AllowedOrigins: []string{"http://app.test"},
		SessionSecret: []byte(strings.Repeat("s", 32)), SessionTTL: time.Hour, WritesPerMinute: 1000, WriteBurst: 1000,
	}
	o, err := auth.New(ctx, auth.Config{Issuer: idp.srv.URL, ClientID: "elenchi-web", ClientSecret: "x",
		PublicURL: cfg.PublicURL, Secret: cfg.SessionSecret})
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Cfg: cfg, OIDC: o}
	h, err := s.Router()
	if err != nil {
		t.Fatal(err)
	}
	return s, h, idp
}

type req struct {
	method, path, body, origin string
	cookies                    []*http.Cookie
	header                     map[string]string
}

func do(h http.Handler, r req) *httptest.ResponseRecorder {
	var body io.Reader
	if r.body != "" {
		body = strings.NewReader(r.body)
	}
	hr := httptest.NewRequest(r.method, "http://app.test"+r.path, body)
	if r.body != "" {
		hr.Header.Set("Content-Type", "application/json")
	}
	if r.origin != "" {
		hr.Header.Set("Origin", r.origin)
	}
	for k, v := range r.header {
		hr.Header.Set(k, v)
	}
	for _, c := range r.cookies {
		hr.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, hr)
	return w
}

func cookie(w *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func login(t *testing.T, h http.Handler, idp *fakeIdP, returnTo, sub, username string) (*httptest.ResponseRecorder, *http.Cookie, string) {
	w := do(h, req{method: "GET", path: "/api/v1/auth/login?return=" + url.QueryEscape(returnTo)})
	if w.Code != http.StatusFound {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	flow := cookie(w, "elenchi_login")
	if flow == nil || !flow.HttpOnly {
		t.Fatal("login must set an HttpOnly flow cookie")
	}
	code, state := idp.authorize(t, w.Header().Get("Location"), sub, username)
	path := "/api/v1/auth/callback?code=" + url.QueryEscape(code) + "&state=" + url.QueryEscape(state)
	return do(h, req{method: "GET", path: path, cookies: []*http.Cookie{flow}}), flow, path
}

func TestOIDCLoginFlow(t *testing.T) {
	_, h, idp := testServer(t)
	sub := "user-" + auth.RandomToken()[:8]

	if w := do(h, req{method: "GET", path: "/api/v1/auth/session"}); !strings.Contains(w.Body.String(), `"mode":"oidc"`) || !strings.Contains(w.Body.String(), `"user":null`) || !strings.Contains(w.Body.String(), `"site":"http://app.test"`) {
		t.Fatalf("anonymous session = %s", w.Body)
	}

	cb, flow, cbPath := login(t, h, idp, "/debates/123?tab=arguments", sub, "Martin Dupré")
	if cb.Code != http.StatusFound || cb.Header().Get("Location") != "http://app.test/debates/123?tab=arguments" {
		t.Fatalf("callback: %d → %q", cb.Code, cb.Header().Get("Location"))
	}
	sess := cookie(cb, auth.SessionCookie)
	if sess == nil || !sess.HttpOnly || sess.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie = %+v", sess)
	}

	me := do(h, req{method: "GET", path: "/api/v1/users/me", cookies: []*http.Cookie{sess}})
	if me.Code != 200 || !strings.Contains(me.Body.String(), `"handle":"martin-dupre`) {
		t.Fatalf("me = %d %s", me.Code, me.Body)
	}

	// Second login with the same subject reuses the account.
	cb2, _, _ := login(t, h, idp, "/", sub, "someone else")
	me2 := do(h, req{method: "GET", path: "/api/v1/users/me", cookies: []*http.Cookie{cookie(cb2, auth.SessionCookie)}})
	if me2.Body.String() != me.Body.String() {
		t.Fatalf("same subject should map to the same user: %s vs %s", me2.Body, me.Body)
	}

	// Replaying the callback (same code and flow cookie) must not create a session.
	if w := do(h, req{method: "GET", path: cbPath, cookies: []*http.Cookie{flow}}); cookie(w, auth.SessionCookie) != nil && cookie(w, auth.SessionCookie).Value != "" {
		t.Fatal("callback replay created a session")
	}

	body := `{"title":"OIDC test","question":"Does login work?","kind":"INQUIRY"}`
	if w := do(h, req{method: "POST", path: "/api/v1/debates", body: body, cookies: []*http.Cookie{sess}, origin: "http://evil.test"}); w.Code != http.StatusForbidden {
		t.Fatalf("cross-site write = %d, want 403", w.Code)
	}
	if w := do(h, req{method: "POST", path: "/api/v1/debates", body: body, cookies: []*http.Cookie{sess}}); w.Code != http.StatusForbidden {
		t.Fatalf("write without Origin/Referer = %d, want 403", w.Code)
	}
	if w := do(h, req{method: "POST", path: "/api/v1/debates", body: body, cookies: []*http.Cookie{sess}, origin: "http://app.test"}); w.Code != http.StatusCreated {
		t.Fatalf("same-origin write = %d %s", w.Code, w.Body)
	}

	// The dev header means nothing in OIDC mode.
	if w := do(h, req{method: "POST", path: "/api/v1/debates", body: body, origin: "http://app.test", header: map[string]string{DevUserHeader: "martin"}}); w.Code != http.StatusUnauthorized {
		t.Fatalf("dev header in oidc mode = %d, want 401", w.Code)
	}

	if w := do(h, req{method: "POST", path: "/api/v1/auth/logout", cookies: []*http.Cookie{sess}, origin: "http://app.test"}); w.Code != http.StatusNoContent {
		t.Fatalf("logout = %d", w.Code)
	}
	if w := do(h, req{method: "GET", path: "/api/v1/users/me", cookies: []*http.Cookie{sess}}); w.Code != http.StatusUnauthorized {
		t.Fatalf("after logout = %d, want 401", w.Code)
	}
}

func TestOIDCRejectsTamperingAndOpenRedirects(t *testing.T) {
	_, h, idp := testServer(t)

	// Wrong state.
	w := do(h, req{method: "GET", path: "/api/v1/auth/login?return=/"})
	flow := cookie(w, "elenchi_login")
	code, _ := idp.authorize(t, w.Header().Get("Location"), "x-"+auth.RandomToken()[:6], "x")
	cb := do(h, req{method: "GET", path: "/api/v1/auth/callback?code=" + url.QueryEscape(code) + "&state=forged", cookies: []*http.Cookie{flow}})
	if cb.Header().Get("Location") != "http://app.test/?login=failed" || cookie(cb, auth.SessionCookie) != nil {
		t.Fatalf("forged state: %q", cb.Header().Get("Location"))
	}

	// Tampered flow cookie.
	w = do(h, req{method: "GET", path: "/api/v1/auth/login?return=/"})
	flow = cookie(w, "elenchi_login")
	code, state := idp.authorize(t, w.Header().Get("Location"), "y-"+auth.RandomToken()[:6], "y")
	flow.Value = "A" + flow.Value[1:]
	cb = do(h, req{method: "GET", path: "/api/v1/auth/callback?code=" + url.QueryEscape(code) + "&state=" + url.QueryEscape(state), cookies: []*http.Cookie{flow}})
	if cookie(cb, auth.SessionCookie) != nil {
		t.Fatal("tampered flow cookie produced a session")
	}

	// Open redirect attempts end on the app's home page.
	for _, evil := range []string{"//evil.test/x", "https://evil.test", "/\\evil.test"} {
		cb, _, _ := login(t, h, idp, evil, "z-"+auth.RandomToken()[:6], "z")
		if got := cb.Header().Get("Location"); got != "http://app.test/" {
			t.Fatalf("return=%q redirected to %q", evil, got)
		}
	}
}

// On a server, the API reaches the provider inside its own network, and browsers at the public address.
func TestOIDCDiscoveryAtAnotherAddress(t *testing.T) {
	public := "https://elenchi.test/auth/realms/elenchi"
	mux := http.NewServeMux()
	inside := httptest.NewServer(mux)
	defer inside.Close()
	mux.HandleFunc("/realm/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": public, "authorization_endpoint": public + "/authorize",
			"token_endpoint": inside.URL + "/token", "jwks_uri": inside.URL + "/jwks"})
	})
	cfg := auth.Config{Issuer: public, Discovery: inside.URL + "/realm", Prompt: "login", ClientID: "elenchi-web",
		PublicURL: "https://elenchi.test", Secret: []byte(strings.Repeat("s", 32))}
	o, err := auth.New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	to, err := o.Begin(httptest.NewRecorder(), "/")
	if err != nil || !strings.HasPrefix(to, public+"/authorize?") || !strings.Contains(to, "prompt=login") {
		t.Fatalf("sent to %q, %v", to, err)
	}
}

func TestHandleBase(t *testing.T) {
	for in, want := range map[string]string{
		"Martin Dupré": "martin-dupre", "léa.dubois@example.org": "lea-dubois", "  ": "user",
		"Ångström_Fan!!": "angstrom_fan", strings.Repeat("a", 40): strings.Repeat("a", 24),
	} {
		if got := auth.HandleBase(in); got != want {
			t.Errorf("HandleBase(%q) = %q, want %q", in, got, want)
		}
	}
}
