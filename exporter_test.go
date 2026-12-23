package main

import (
	"encoding/pem"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// standIn answers the four questions like cPanel 134, and counts them.
type standIn struct {
	asked   atomic.Int32
	answers map[string]string // a file of testdata for each question
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.asked.Add(1)
	if r.Header.Get("Authorization") != "cpanel demo:TESTTOKEN" {
		http.Error(w, "<html>Access denied</html>", http.StatusForbidden)
		return
	}
	answer := s.answers[strings.TrimPrefix(r.URL.Path, "/execute/")]
	if strings.HasPrefix(answer, "{") {
		io.WriteString(w, answer)
		return
	}
	http.ServeFile(w, r, filepath.Join("testdata", answer))
}

func server(t *testing.T) (*standIn, *collector) {
	t.Helper()
	cpanel := &standIn{answers: map[string]string{
		"ResourceUsage/get_usages": "usage.json", "Quota/get_quota_info": "quota.json",
		"Email/list_pops_with_disk": "mailboxes.json", "SSL/installed_hosts": "certificates.json",
	}}
	https := httptest.NewUnstartedServer(cpanel)
	https.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelInfo)
	https.StartTLS()
	t.Cleanup(https.Close)
	folder := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(folder, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	account := &Account{
		Host: https.Listener.Addr().String(), User: "demo", TokenFile: write("token", "TESTTOKEN\n"),
		CAFile: write("ca.pem", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: https.Certificate().Raw}))),
	}
	if err := account.check(); err != nil {
		t.Fatal(err)
	}
	return cpanel, &collector{name: "shop", account: account, fresh: time.Hour, timeout: 5 * time.Second, log: slog.New(slog.DiscardHandler)}
}

func compare(t *testing.T, c *collector, want string, names ...string) {
	t.Helper()
	if err := testutil.CollectAndCompare(accounts{c}, strings.NewReader(want), names...); err != nil {
		t.Error(err)
	}
}

func TestEverything(t *testing.T) {
	cpanel, c := server(t)
	want, err := os.ReadFile("testdata/metrics.txt")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, line := range strings.Split(string(want), "\n") {
		if name, found := strings.CutPrefix(line, "# TYPE "); found {
			names = append(names, strings.Fields(name)[0])
		}
	}
	compare(t, c, string(want), names...)
	// No quota, no limit: there is no number to divide by.
	compare(t, c, "", "cpanel_mailboxes_limit")
	if problems, err := testutil.CollectAndLint(accounts{c}); err != nil || len(problems) > 0 {
		t.Error(problems, err)
	}
	if asked := cpanel.asked.Load(); asked != 4 {
		t.Errorf("cPanel was asked %d times, want 4: the answers are kept for a while", asked)
	}
}

func TestIgnore(t *testing.T) {
	_, c := server(t)
	c.account.Ignore = "^dev[.@]"
	if err := c.account.check(); err != nil {
		t.Fatal(err)
	}
	compare(t, c, `
# HELP cpanel_certificate_self_signed Whether browsers warn about the certificate because it is self-signed.
# TYPE cpanel_certificate_self_signed gauge
cpanel_certificate_self_signed{account="shop",domain="example.com"} 0
`, "cpanel_certificate_self_signed")
	if n := testutil.CollectAndCount(accounts{c}, "cpanel_mailbox_used_bytes"); n != 2 {
		t.Errorf("%d mailboxes, want 2", n)
	}
}

func TestAFeatureThePlanDoesNotHave(t *testing.T) {
	cpanel, c := server(t)
	cpanel.answers["SSL/installed_hosts"] = `{"status":0,"errors":["You do not have the feature “sslinstall”."],"data":null}`
	compare(t, c, `
# HELP cpanel_collector_success Whether cPanel answered this question. A plan may not have every feature.
# TYPE cpanel_collector_success gauge
cpanel_collector_success{account="shop",collector="certificates"} 0
cpanel_collector_success{account="shop",collector="files"} 1
cpanel_collector_success{account="shop",collector="mailboxes"} 1
cpanel_collector_success{account="shop",collector="usage"} 1
# HELP cpanel_up Whether cPanel answered with this account's token.
# TYPE cpanel_up gauge
cpanel_up{account="shop"} 1
`, "cpanel_collector_success", "cpanel_up")
}

func TestDown(t *testing.T) {
	down := `
# HELP cpanel_up Whether cPanel answered with this account's token.
# TYPE cpanel_up gauge
cpanel_up{account="shop"} 0
`
	names := []string{"cpanel_up", "cpanel_disk_used_bytes", "cpanel_files_used", "cpanel_collector_success"}

	cpanel, c := server(t)
	os.WriteFile(c.account.TokenFile, []byte("WRONG"), 0o600)
	compare(t, c, down, names...)
	if asked := cpanel.asked.Load(); asked != 1 {
		t.Errorf("a refused token was tried %d times, want 1: more looks like an attack", asked)
	}

	cpanel, c = server(t)
	os.WriteFile(c.account.TokenFile, nil, 0o600)
	compare(t, c, down, names...)
	if asked := cpanel.asked.Load(); asked != 0 {
		t.Errorf("asked %d times without a token", asked)
	}

	cpanel, c = server(t)
	cpanel.answers["ResourceUsage/get_usages"] = "metrics.txt" // another program on this port
	compare(t, c, down, names...)

	_, c = server(t)
	c.account.CAFile = ""
	compare(t, c, down, names...)

	_, c = server(t)
	c.account.Host = "127.0.0.1:1"
	compare(t, c, down, names...)
}

func TestARedirectDoesNotCarryTheToken(t *testing.T) {
	var leaked atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { leaked.Store(true) }))
	defer other.Close()
	_, c := server(t)
	redirect := httptest.NewTLSServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer redirect.Close()
	os.WriteFile(c.account.CAFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: redirect.Certificate().Raw}), 0o600)
	c.account.Host = redirect.Listener.Addr().String()
	if testutil.CollectAndCount(accounts{c}, "cpanel_up"); leaked.Load() {
		t.Error("the redirect was followed")
	}
}

func TestConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	for content, want := range map[string]string{
		"": "no accounts",
		"accounts: {shop: {host: a.example.com, user: shop, token_env: T}}":                          "",
		"accounts: {shop: {host: a.example.com:2443, user: shop, token_file: t, ignore: '^dev[.]'}}": "",
		"accounts: {shop: {host: a.example.com, user: shop}}":                                        "set either token_file or token_env",
		"accounts: {shop: {host: a.example.com, user: shop, token_env: T, token_file: t}}":           "set either token_file or token_env",
		"accounts: {shop: {user: shop, token_env: T}}":                                               "host and user are required",
		"accounts: {shop: }": "host and user are required",
		"accounts: {shop: {host: 'https://a.example.com', user: shop, token_env: T}}":    "not an address",
		"accounts: {shop: {host: a.example.com, user: shop, token_env: T, ignore: '('}}": "missing closing",
		"accounts: {shop: {host: a.example.com, user: shop, token: plain}}":              "field token not found",
	} {
		os.WriteFile(path, []byte(content), 0o600)
		config, err := LoadConfig(path)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q gives %v, want %q", content, err, want)
		}
		if want == "" && !strings.Contains(config.Accounts["shop"].Host, ":2") {
			t.Errorf("%q has no port", config.Accounts["shop"].Host)
		}
	}
	if _, err := LoadConfig("cpanel_exporter.yml"); err != nil {
		t.Error("the example: ", err)
	}
}
