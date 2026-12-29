package webpage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestPublic(t *testing.T) {
	for a, want := range map[string]bool{
		"93.184.215.14": true, "2606:4700::1111": true, "8.8.8.8": true,
		"127.0.0.1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false, "169.254.169.254": false, "0.0.0.0": false, "100.64.0.1": false,
		"224.0.0.1": false, "255.255.255.255": false, "198.18.0.1": false, "240.0.0.1": false,
		"::1": false, "::": false, "fe80::1": false, "fd00::1": false, "ff02::1": false, "::ffff:127.0.0.1": false, "::ffff:10.0.0.1": false, "::127.0.0.1": false,
		"64:ff9b::7f00:1": false, "2002:7f00:1::": false, "2001:0:4136:e378::1": false,
	} {
		if Public(netip.MustParseAddr(a)) != want {
			t.Errorf("Public(%s) = %v", a, !want)
		}
	}
}

func TestCopyRefusesWhatIsNotPublic(t *testing.T) {
	asked := 0
	inside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { asked++ }))
	defer inside.Close()
	c := New()
	for _, at := range []string{"file:///etc/passwd", "ftp://example.org/", "gopher://example.org/", "example.org", "", "http://", inside.URL, "http://user:pass@example.org/", "http://example.org:5432/"} {
		if _, err := c.Copy(context.Background(), at); !errors.Is(err, ErrAddress) {
			t.Errorf("%q: %v", at, err)
		}
	}
	for _, at := range []string{"http://127.0.0.1/", "http://localhost/", "http://[::1]/", "http://169.254.169.254/latest/meta-data", "http://[::ffff:127.0.0.1]/", "http://2130706433/"} {
		if _, err := c.Copy(context.Background(), at); !errors.Is(err, ErrUnreachable) {
			t.Errorf("%q: %v", at, err)
		}
	}
	// The connection itself is refused, whatever the port and however one came to it.
	anyPort := with(Public, func(*url.URL) error { return nil })
	if _, err := anyPort.Copy(context.Background(), inside.URL); !errors.Is(err, ErrUnreachable) || asked > 0 {
		t.Errorf("this machine was reached: %v", err)
	}
}

func TestRedirectsAreChecked(t *testing.T) {
	inside := 0
	var to string
	mux := http.NewServeMux()
	mux.HandleFunc("/inside", func(http.ResponseWriter, *http.Request) { inside++ })
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, to, http.StatusFound) })
	server := httptest.NewServer(mux)
	defer server.Close()
	// Only the address that was given is let through: what it leads to goes by the rules.
	c := with(func(netip.Addr) bool { return true }, func(u *url.URL) error {
		if u.String() == server.URL+"/" {
			return nil
		}
		return address(u)
	})
	for _, to = range []string{server.URL + "/inside", "file:///etc/passwd", "http://user@example.org/"} {
		if _, err := c.Copy(context.Background(), server.URL+"/"); !errors.Is(err, ErrUnreachable) {
			t.Errorf("to %s: %v", to, err)
		}
	}
	if inside > 0 {
		t.Error("a redirect was followed")
	}
	if _, err := ForTests().Copy(context.Background(), server.URL+"/loop"); !errors.Is(err, ErrUnreachable) {
		t.Errorf("a loop: %v", err)
	}
}

func TestCopy(t *testing.T) {
	kind, size, status := "text/html; charset=utf-8", 10, 200
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusMovedPermanently)
			return
		}
		if r.Header.Get("Cookie")+r.Header.Get("Referer") != "" {
			t.Error("it tells who asks")
		}
		w.Header().Set("Content-Type", kind)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(strings.Repeat("a", size)))
	}))
	defer server.Close()
	copyIt := func() (Page, error) { return ForTests().Copy(context.Background(), server.URL+"/old#part") }
	if p, err := copyIt(); err != nil || p.URL != server.URL+"/new" || len(p.Data) != 10 || p.PDF {
		t.Fatalf("%+v %v", p, err)
	}
	size = maxPage + 1
	if _, err := copyIt(); !errors.Is(err, ErrTooBig) {
		t.Errorf("too long: %v", err)
	}
	if kind = "application/pdf"; true {
		if p, err := copyIt(); err != nil || !p.PDF {
			t.Errorf("a PDF: %v", err)
		}
	}
	size, kind = 10, "image/png"
	if _, err := copyIt(); !errors.Is(err, ErrKind) {
		t.Errorf("an image: %v", err)
	}
	kind, status = "text/html", 404
	if _, err := copyIt(); !errors.Is(err, ErrUnreachable) || !errors.Is(err, ErrGone) {
		t.Errorf("missing: %v", err)
	}
	status = 503
	if _, err := copyIt(); !errors.Is(err, ErrUnreachable) || errors.Is(err, ErrGone) {
		t.Errorf("out of order: %v", err)
	}
}
