package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// access is what a machine token and the login of the command line contain.
type access struct {
	Secret      string   `json:"s"`
	Fingerprint string   `json:"f"`
	Addresses   []string `json:"a"`
}

const tokenPrefix = "hgm1."

func parseToken(s string) (access, error) {
	var a access
	body, ok := strings.CutPrefix(strings.TrimSpace(s), tokenPrefix)
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if !ok || err != nil || json.Unmarshal(raw, &a) != nil || a.Secret == "" || len(a.Addresses) == 0 {
		return a, errors.New("the token is not valid. It starts with hgm1. and is created with: homegrown machine add")
	}
	return a, nil
}

// loginFile is where "homegrown login" stores the session.
func loginFile() string {
	if f := os.Getenv("HOMEGROWN_LOGIN"); f != "" {
		return f
	}
	dir, _ := os.UserConfigDir()
	return filepath.Join(dir, "homegrown", "login.json")
}

func readLogin(file string) (access, error) {
	var a access
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return a, errors.New("set a token for the provider, or HOMEGROWN_TOKEN, or sign in with: homegrown login")
	}
	if err == nil {
		err = json.Unmarshal(raw, &a)
	}
	return a, err
}

type client struct{ access access }

// failure is an answer that another server would give as well.
type failure struct {
	code int
	text string
}

func (f failure) Error() string { return f.text }

func route(parts ...string) string {
	p := "/api/v1"
	for _, s := range parts {
		p += "/" + url.PathEscape(s)
	}
	return p
}

// call tries the addresses of the garden one after another.
func (c *client) call(ctx context.Context, method, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	var all []error
	for _, to := range c.access.Addresses {
		err := c.once(ctx, to, method, path, body, out)
		var f failure
		if err == nil || errors.As(err, &f) && f.code < 500 {
			return err
		}
		all = append(all, fmt.Errorf("%s: %w", to, err))
	}
	return errors.Join(all...)
}

func (c *client) once(ctx context.Context, to, method, path string, body []byte, out any) error {
	host, _, err := net.SplitHostPort(to)
	if err != nil {
		return err
	}
	t := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: 4 * time.Second}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 30 * time.Second,
	}
	defer t.CloseIdleConnections()
	// A name has a public certificate, a number the garden's own.
	if _, err := netip.ParseAddr(host); err == nil {
		t.TLSClientConfig = gardenTLS(c.access.Fingerprint)
	}
	r, err := http.NewRequestWithContext(ctx, method, "https://"+to+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+c.access.Secret)
	h := http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := h.Do(r)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct{ Error string }
		if json.Unmarshal(raw, &e) != nil || e.Error == "" {
			e.Error = resp.Status
		}
		return failure{resp.StatusCode, e.Error}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// gardenTLS accepts only servers with a certificate of the garden that the
// token names. The garden sends its own certificate last.
func gardenTLS(fingerprint string) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		// The usual check needs a known root. VerifyConnection replaces it.
		InsecureSkipVerify: true, //nolint:gosec
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) < 2 {
				return errors.New("this server does not belong to a garden")
			}
			root := s.PeerCertificates[len(s.PeerCertificates)-1]
			h := sha256.Sum256(root.Raw)
			if fingerprint == "" || hex.EncodeToString(h[:]) != fingerprint {
				return errors.New("this server belongs to another garden than the token")
			}
			pool := x509.NewCertPool()
			pool.AddCert(root)
			_, err := s.PeerCertificates[0].Verify(x509.VerifyOptions{Roots: pool, DNSName: "node.homegrown.internal"})
			return err
		},
	}
}

// find returns the entry of a list, or nil if there is none.
func find[T any](ctx context.Context, c *client, path string, is func(T) bool) (*T, error) {
	var all []T
	if err := c.call(ctx, http.MethodGet, path, nil, &all); err != nil {
		return nil, err
	}
	for _, v := range all {
		if is(v) {
			return &v, nil
		}
	}
	return nil, nil
}

func isNotFound(err error) bool {
	var f failure
	return errors.As(err, &f) && f.code == http.StatusNotFound
}
