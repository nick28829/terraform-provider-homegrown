package provider

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	pschema "github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// garden starts a server with certificates like those of a garden.
func garden(t *testing.T, h http.HandlerFunc) *client {
	t.Helper()
	cert := func(tpl, parent *x509.Certificate, by *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if by == nil {
			parent, by = tpl, key
		}
		tpl.SerialNumber, tpl.NotAfter = big.NewInt(1), time.Now().Add(time.Hour)
		raw, err := x509.CreateCertificate(rand.Reader, tpl, parent, &key.PublicKey, by)
		if err != nil {
			t.Fatal(err)
		}
		c, err := x509.ParseCertificate(raw)
		if err != nil {
			t.Fatal(err)
		}
		return c, key
	}
	ca, caKey := cert(&x509.Certificate{Subject: pkix.Name{CommonName: "garden"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}, nil, nil)
	leaf, key := cert(&x509.Certificate{DNSNames: []string{"node.homegrown.internal"}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}, ca, caKey)
	s := httptest.NewUnstartedServer(h)
	s.TLS = &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{leaf.Raw, ca.Raw}, PrivateKey: key}}}
	s.StartTLS()
	t.Cleanup(s.Close)
	hash := sha256.Sum256(ca.Raw)
	return &client{access{Secret: "s", Fingerprint: hex.EncodeToString(hash[:]), Addresses: []string{s.Listener.Addr().String()}}}
}

func TestClient(t *testing.T) {
	calls := 0
	c := garden(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer s" {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/api/v1/bad" {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"Error":"not like this"}`))
			return
		}
		_, _ = w.Write([]byte(`"yes"`))
	})
	good := c.access.Addresses[0]
	var out string
	c.access.Addresses = []string{"127.0.0.1:1", good} // the first server is down
	if err := c.call(t.Context(), "GET", "/api/v1/x", nil, &out); err != nil || out != "yes" {
		t.Fatal(err, out)
	}
	// Another server would not answer differently.
	calls, c.access.Addresses = 0, []string{good, good}
	if err := c.call(t.Context(), "GET", "/api/v1/bad", nil, nil); err == nil || err.Error() != "not like this" || calls != 1 {
		t.Fatal(err, calls)
	}
	calls, c.access.Fingerprint = 0, strings.Repeat("0", 64)
	if err := c.call(t.Context(), "GET", "/api/v1/x", nil, nil); err == nil || calls != 0 {
		t.Fatal("another garden got the token")
	}
	c.access.Fingerprint = ""
	if err := c.call(t.Context(), "GET", "/api/v1/x", nil, nil); err == nil || calls != 0 {
		t.Fatal("a server got the token without a check")
	}
}

func TestToken(t *testing.T) {
	raw, _ := json.Marshal(access{"s", "f", []string{"1.2.3.4:7443"}})
	if a, err := parseToken(" hgm1." + base64.RawURLEncoding.EncodeToString(raw) + "\n"); err != nil || a.Secret != "s" {
		t.Fatal(a, err)
	}
	for _, s := range []string{"", "hgm1.", "hgi1." + base64.RawURLEncoding.EncodeToString(raw), "hgm1.e30"} {
		if _, err := parseToken(s); err == nil {
			t.Errorf("%q is accepted", s)
		}
	}
}

func TestWait(t *testing.T) {
	waitEvery, settled, waitFor = time.Millisecond, 20*time.Millisecond, 2*time.Second
	list := func(failed string, containers ...string) string {
		return fmt.Sprintf(`[{"Project":"p","Name":"a","State":{"Failed":%q,"Message":"it crashed"},"Containers":[%s]}]`, failed, strings.Join(containers, ","))
	}
	now, starting, old := `{"Current":true,"Ready":true}`, `{"Current":true}`, `{"Ready":true}`
	for name, tc := range map[string]struct {
		answers []string // the last one stays
		err     string
	}{
		"works":        {[]string{list("", old), list("", starting, old), list("", now, old), list("", now)}, ""},
		"does not":     {[]string{list("", starting, old), list("2", old)}, "it crashed"},
		"old failure":  {[]string{list("1", old), list("", starting, old), list("", now)}, ""},
		"was deleted":  {[]string{list("", old), "[]"}, "a"},
		"server busy":  {[]string{"", list("", now)}, ""},
		"undone again": {[]string{list("", now, old), list("2", old)}, "it crashed"},
	} {
		i := 0
		a := &app{base{garden(t, func(w http.ResponseWriter, _ *http.Request) {
			s := tc.answers[min(i, len(tc.answers)-1)]
			i++
			if s == "" {
				w.WriteHeader(503)
			}
			_, _ = w.Write([]byte(s))
		})}}
		var d diag.Diagnostics
		a.wait(t.Context(), &d, appModel{Project: types.StringValue("p"), Name: types.StringValue("a"), Replicas: types.Int64Value(1), Wait: types.BoolValue(true)})
		got := ""
		if d.HasError() {
			got = d[0].Detail()
		}
		if got != tc.err {
			t.Errorf("%s: %q, want %q", name, got, tc.err)
		}
	}
}

var update = flag.Bool("update", false, "write the documentation")

// The documentation comes from the schemas. Write it with: make docs
func TestDocs(t *testing.T) {
	ctx, p := context.Background(), New("test")()
	var ps provider.SchemaResponse
	p.Schema(ctx, provider.SchemaRequest{}, &ps)
	if d := ps.Schema.ValidateImplementation(ctx); d.HasError() {
		t.Fatal(d)
	}
	token := ps.Schema.Attributes["token"].(pschema.StringAttribute)
	pages := map[string]string{"index.md": page("Homegrown provider", "", ps.Schema.MarkdownDescription, "provider", "- `token` (optional, sensitive): "+token.MarkdownDescription+"\n", "")}
	for _, f := range p.Resources(ctx) {
		r := f()
		var m resource.MetadataResponse
		var s resource.SchemaResponse
		r.Metadata(ctx, resource.MetadataRequest{}, &m)
		r.Schema(ctx, resource.SchemaRequest{}, &s)
		if d := s.Schema.ValidateImplementation(ctx); d.HasError() {
			t.Fatal(m.TypeName, d)
		}
		short := strings.TrimPrefix(m.TypeName, "homegrown_")
		id := map[string]string{"project": "shop", "gateway": "server-1", "registry": "shop/ghcr.io"}[short]
		if id == "" {
			id = "shop/name"
		}
		pages["resources/"+short+".md"] = page(m.TypeName, "Resource ", s.Schema.MarkdownDescription, short, attributes(s.Schema), "## Import\n\n```shell\ntofu import "+m.TypeName+".example "+id+"\n```\n")
	}
	for name, text := range pages {
		file := filepath.Join("../../docs", name)
		if *update {
			if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if old, _ := os.ReadFile(file); string(old) != text {
			t.Errorf("%s is out of date, run: make docs", name)
		}
	}
}

func page(title, kind, about, example, list, end string) string {
	hcl, err := os.ReadFile(filepath.Join("../../examples", example+".tf"))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("---\npage_title: %q\n---\n\n# %s%s\n\n%s\n\n## Example\n\n```terraform\n%s```\n\n## Attributes\n\n%s\n%s", title, kind, title, about, hcl, list, end)
}

func attributes(s schema.Schema) string {
	var need, may []string
	for name, a := range s.Attributes {
		what := map[bool]string{true: "required", false: "optional"}[a.IsRequired()]
		if a.IsWriteOnly() {
			what += ", never stored"
		}
		line := fmt.Sprintf("- `%s` (%s): %s\n", name, what, a.GetMarkdownDescription())
		if a.IsRequired() {
			need = append(need, line)
		} else {
			may = append(may, line)
		}
	}
	slices.Sort(need)
	slices.Sort(may)
	return strings.Join(append(need, may...), "")
}
