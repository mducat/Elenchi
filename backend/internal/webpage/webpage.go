// Package webpage copies one public page of the web, for somebody who gives its address. The program that asks can reach
// more than they can, such as the other machines of its network: only public addresses are ever connected to.
package webpage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

var (
	ErrAddress     = errors.New("not the address of a page")
	ErrUnreachable = errors.New("no public page answers at this address")      // the same for an internal address, which is not told apart
	ErrGone        = errors.New("the site says that this page does not exist") // comes with ErrUnreachable
	ErrKind        = errors.New("neither a page nor a PDF file")
	ErrTooBig      = errors.New("the page is too long")
)

const (
	timeout   = 20 * time.Second
	redirects = 5
	maxPage   = 5 << 20 // once unzipped
	maxPDF    = 20 << 20
	maxURL    = 2000
)

// Page is what was at an address. PDF tells what it is, a page otherwise.
type Page struct {
	URL         string // where the redirects led
	ContentType string
	PDF         bool
	Data        []byte
}

// A Copier fetches pages. Tests let it reach their own servers.
type Copier struct {
	client *http.Client
	check  func(*url.URL) error
}

func New() *Copier { return with(Public, address) }

// ForTests reaches this machine, on any port.
func ForTests() *Copier {
	return with(func(netip.Addr) bool { return true }, func(*url.URL) error { return nil })
}

func with(allowed func(netip.Addr) bool, check func(*url.URL) error) *Copier {
	// The address is checked when the connection is made: a name can lead elsewhere from one moment to the next.
	dialer := &net.Dialer{Timeout: 8 * time.Second, ControlContext: func(_ context.Context, _, addr string, _ syscall.RawConn) error {
		to, err := netip.ParseAddrPort(addr)
		if err != nil || !allowed(to.Addr()) {
			return ErrUnreachable
		}
		return nil
	}}
	return &Copier{check: check, client: &http.Client{
		Timeout: timeout,
		// No proxy: it would make the connection instead, to whatever it can reach.
		Transport: &http.Transport{Proxy: nil, DialContext: dialer.DialContext, TLSHandshakeTimeout: 8 * time.Second, ResponseHeaderTimeout: 15 * time.Second,
			MaxResponseHeaderBytes: 64 << 10, DisableKeepAlives: true, ForceAttemptHTTP2: true},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > redirects {
				return ErrUnreachable
			}
			r.Header.Del("Referer")
			return check(r.URL)
		},
	}}
}

// address accepts what leads to a site: not another protocol, nor a port where something else than a site may answer.
func address(u *url.URL) error {
	port := u.Port()
	if u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil || port != "" && port != "80" && port != "443" {
		return ErrAddress
	}
	return nil
}

// Copy reads the page at an address, without its images nor its scripts, and runs nothing of it.
func (c *Copier) Copy(ctx context.Context, at string) (Page, error) {
	u, err := url.Parse(strings.TrimSpace(at))
	if err != nil || len(at) > maxURL || c.check(u) != nil {
		return Page{}, ErrAddress
	}
	u.Fragment = ""
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Page{}, ErrAddress
	}
	req.Header.Set("Accept", "text/html, application/xhtml+xml, text/plain;q=0.8, application/pdf;q=0.8")
	req.Header.Set("Accept-Language", "fr, en;q=0.8")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Elenchi)")
	res, err := c.client.Do(req)
	if err != nil {
		return Page{}, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone {
		return Page{}, fmt.Errorf("%w: %w", ErrUnreachable, ErrGone)
	}
	if res.StatusCode != http.StatusOK {
		return Page{}, fmt.Errorf("%w: status %d", ErrUnreachable, res.StatusCode)
	}
	p, most := Page{URL: res.Request.URL.String(), ContentType: res.Header.Get("Content-Type")}, int64(maxPage)
	switch kind, _, _ := mime.ParseMediaType(p.ContentType); kind {
	case "text/html", "application/xhtml+xml", "text/plain":
	case "application/pdf":
		p.PDF, most = true, maxPDF
	default:
		return Page{}, ErrKind
	}
	if len(p.URL) > maxURL {
		return Page{}, ErrAddress
	}
	if p.Data, err = io.ReadAll(io.LimitReader(res.Body, most+1)); err != nil {
		return Page{}, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	if int64(len(p.Data)) > most {
		return Page{}, ErrTooBig
	}
	return p, nil
}

// reserved are the addresses that IANA keeps out of the public Internet, beyond what netip tells, and those that carry
// another address inside, which could be a private one.
var reserved = func() (out []netip.Prefix) {
	for _, s := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

var global6 = netip.MustParsePrefix("2000::/3") // all that is given out in IPv6

// Public tells whether an address is one of the public Internet.
func Public(a netip.Addr) bool {
	if a.Zone() != "" {
		return false
	}
	a = a.Unmap()
	if !a.IsValid() || !a.IsGlobalUnicast() || a.IsPrivate() || a.Is6() && !global6.Contains(a) {
		return false
	}
	for _, p := range reserved {
		if p.Contains(a) {
			return false
		}
	}
	return true
}
