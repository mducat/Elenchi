// Package auth implements OpenID Connect login (authorization code + PKCE) and the
// opaque server-side session tokens used afterwards (§12.1).
//
// Security properties:
//   - the browser never sees an OAuth token: the API exchanges the code itself;
//   - state, nonce and PKCE verifier travel in a short-lived, HMAC-signed, HttpOnly
//     cookie scoped to /api/v1/auth, so callbacks cannot be forged or replayed;
//   - session tokens are 256-bit random values; only their SHA-256 is stored;
//   - only the issuer+subject pair is kept as security identity — no e-mail, no
//     profile data (data minimisation, §12.8). The public handle is derived once.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	SessionCookie = "elenchi_session"
	flowCookie    = "elenchi_login"
	flowPath      = "/api/v1/auth"
	flowTTL       = 10 * time.Minute
)

// Config holds what the login flow needs.
type Config struct {
	Issuer       string
	Discovery    string // where the API reads the provider's settings, when it reaches it at another address than browsers do
	Prompt       string // OIDC prompt parameter; "login" has the provider ask for the password each time
	ClientID     string
	ClientSecret string
	Scopes       []string
	PublicURL    string // browser-facing origin; the callback is PublicURL + /api/v1/auth/callback
	Secret       []byte // HMAC key for the flow cookie
	Secure       bool   // Secure cookies (true behind HTTPS)
}

// OIDC is a configured relying party.
type OIDC struct {
	cfg      Config
	verifier *oidc.IDTokenVerifier
	oauth    oauth2.Config
}

// New performs OIDC discovery against the issuer.
func New(ctx context.Context, cfg Config) (*OIDC, error) {
	from := cfg.Issuer
	if cfg.Discovery != "" { // the ID tokens must still name the issuer
		ctx, from = oidc.InsecureIssuerURLContext(ctx, cfg.Issuer), cfg.Discovery
	}
	p, err := oidc.NewProvider(ctx, from)
	if err != nil {
		return nil, fmt.Errorf("OIDC discovery at %s: %w", from, err)
	}
	scopes := cfg.Scopes
	if len(scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "profile"}
	}
	return &OIDC{
		cfg:      cfg,
		verifier: p.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
		oauth: oauth2.Config{
			ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, Endpoint: p.Endpoint(),
			RedirectURL: cfg.PublicURL + flowPath + "/callback", Scopes: scopes,
		},
	}, nil
}

type flowState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Return   string `json:"r"`
	Expires  int64  `json:"e"`
}

// SafeReturn keeps only same-site relative paths (prevents open redirects).
func SafeReturn(r string) string {
	if !strings.HasPrefix(r, "/") || strings.HasPrefix(r, "//") || strings.HasPrefix(r, "/\\") || strings.ContainsAny(r, "\r\n") {
		return "/"
	}
	return r
}

// Begin stores the flow state in a signed cookie and returns the IdP URL to redirect to.
func (o *OIDC) Begin(w http.ResponseWriter, returnTo string) (string, error) {
	st := flowState{State: RandomToken(), Nonce: RandomToken(), Verifier: oauth2.GenerateVerifier(),
		Return: SafeReturn(returnTo), Expires: time.Now().Add(flowTTL).Unix()}
	payload, _ := json.Marshal(st)
	http.SetCookie(w, &http.Cookie{
		Name: flowCookie, Value: o.sign(payload), Path: flowPath, MaxAge: int(flowTTL.Seconds()),
		HttpOnly: true, Secure: o.cfg.Secure, SameSite: http.SameSiteLaxMode,
	})
	opts := []oauth2.AuthCodeOption{oidc.Nonce(st.Nonce), oauth2.S256ChallengeOption(st.Verifier)}
	if o.cfg.Prompt != "" {
		opts = append(opts, oauth2.SetAuthURLParam("prompt", o.cfg.Prompt))
	}
	return o.oauth.AuthCodeURL(st.State, opts...), nil
}

// Identity is what we keep from the ID token.
type Identity struct {
	Subject       string // issuer|sub — the stable security identity
	SuggestedName string // for the initial public handle only; not stored as such
	Return        string
}

var ErrFlow = errors.New("auth: invalid or expired login attempt")

// Complete validates the callback (state, code exchange with PKCE, ID token, nonce).
func (o *OIDC) Complete(ctx context.Context, w http.ResponseWriter, r *http.Request) (Identity, error) {
	c, err := r.Cookie(flowCookie)
	// The flow cookie is single-use.
	http.SetCookie(w, &http.Cookie{Name: flowCookie, Value: "", Path: flowPath, MaxAge: -1, HttpOnly: true, Secure: o.cfg.Secure, SameSite: http.SameSiteLaxMode})
	if err != nil {
		return Identity{}, ErrFlow
	}
	payload, ok := o.verify(c.Value)
	if !ok {
		return Identity{}, ErrFlow
	}
	var st flowState
	if json.Unmarshal(payload, &st) != nil || time.Now().Unix() > st.Expires {
		return Identity{}, ErrFlow
	}
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		return Identity{}, fmt.Errorf("%w: identity provider returned %q", ErrFlow, e)
	}
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(st.State)) != 1 {
		return Identity{}, ErrFlow
	}
	tok, err := o.oauth.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(st.Verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("%w: code exchange failed: %v", ErrFlow, err)
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return Identity{}, fmt.Errorf("%w: no id_token in token response", ErrFlow)
	}
	idt, err := o.verifier.Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: id_token: %v", ErrFlow, err)
	}
	if subtle.ConstantTimeCompare([]byte(idt.Nonce), []byte(st.Nonce)) != 1 {
		return Identity{}, fmt.Errorf("%w: nonce mismatch", ErrFlow)
	}
	var claims struct {
		PreferredUsername string `json:"preferred_username"`
		Nickname          string `json:"nickname"`
		Name              string `json:"name"`
		GivenName         string `json:"given_name"`
	}
	_ = idt.Claims(&claims)
	name := firstNonEmpty(claims.PreferredUsername, claims.Nickname, claims.Name, claims.GivenName)
	return Identity{Subject: idt.Issuer + "|" + idt.Subject, SuggestedName: name, Return: st.Return}, nil
}

func (o *OIDC) sign(payload []byte) string {
	m := hmac.New(sha256.New, o.cfg.Secret)
	m.Write(payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (o *OIDC) verify(v string) ([]byte, bool) {
	p, s, ok := strings.Cut(v, ".")
	if !ok {
		return nil, false
	}
	payload, err1 := base64.RawURLEncoding.DecodeString(p)
	sig, err2 := base64.RawURLEncoding.DecodeString(s)
	if err1 != nil || err2 != nil {
		return nil, false
	}
	m := hmac.New(sha256.New, o.cfg.Secret)
	m.Write(payload)
	return payload, hmac.Equal(sig, m.Sum(nil))
}

// RandomToken returns 256 random bits, base64url-encoded.
func RandomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand failure is unrecoverable
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashToken is what the database stores for a session token.
func HashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

var nonHandle = regexp.MustCompile(`[^a-z0-9_-]+`)

// HandleBase turns a display name into a valid handle stem (^[a-z0-9][a-z0-9_-]{1,31}$).
func HandleBase(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.NewReplacer("à", "a", "â", "a", "ä", "a", "á", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
		"î", "i", "ï", "i", "í", "i", "ô", "o", "ö", "o", "ó", "o", "ù", "u", "û", "u", "ü", "u", "ú", "u", "ñ", "n", "ß", "ss", "å", "a", "ø", "o", "æ", "ae", "œ", "oe", "ÿ", "y").Replace(s)
	if at := strings.IndexByte(s, '@'); at > 0 {
		s = s[:at]
	}
	s = strings.Trim(nonHandle.ReplaceAllString(s, "-"), "-_")
	if len(s) > 24 {
		s = strings.Trim(s[:24], "-_")
	}
	if len(s) < 2 {
		s = "user"
	}
	return s
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
