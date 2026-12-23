package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// errAccount means that no other question to this account will be answered either.
var errAccount = errors.New("account cannot be read")

// Number is a figure from cPanel, which writes them as numbers or as text, and "no limit" as null, 0 or "unlimited".
type Number float64

// UnmarshalJSON never fails: what is not a number is 0, which cPanel also uses for "no limit".
func (n *Number) UnmarshalJSON(raw []byte) error {
	value, err := strconv.ParseFloat(strings.Trim(string(raw), `"`), 64)
	if err != nil || value != value {
		value = 0
	}
	*n = Number(value)
	return nil
}

// The four answers of cPanel's UAPI, with the fields that are used here.
type (
	resourceUsage []struct {
		ID      string `json:"id"`
		Usage   Number `json:"usage"`
		Maximum Number `json:"maximum"`
	}
	quotaInfo struct {
		InodesUsed Number `json:"inodes_used"`
		InodeLimit Number `json:"inode_limit"`
	}
	mailboxes []struct {
		Email string `json:"email"`
		Used  Number `json:"_diskused"`
		Quota Number `json:"_diskquota"`
	}
	installedHosts []struct {
		ServerName  string `json:"servername"`
		Certificate struct {
			NotAfter   Number `json:"not_after"`
			SelfSigned Number `json:"is_self_signed"`
		} `json:"certificate"`
	}
)

// client asks one cPanel account questions. It only reads.
type client struct {
	account *Account
	token   string
	http    *http.Client
}

func newClient(account *Account, timeout time.Duration) (*client, error) {
	token, err := account.Token()
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, Proxy: http.ProxyFromEnvironment}
	if account.CAFile != "" {
		pem, err := os.ReadFile(account.CAFile)
		if err != nil {
			return nil, err
		}
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("%s holds no certificate", account.CAFile)
		}
		transport.TLSClientConfig.RootCAs = pool
	}
	return &client{account: account, token: token, http: &http.Client{
		Timeout:   timeout,
		Transport: transport,
		// A redirect could carry the token to another server.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c *client) close() { c.http.CloseIdleConnections() }

// ask calls one UAPI function, such as "Quota/get_quota_info", and reads its data.
func (c *client) ask(ctx context.Context, function string, data any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+c.account.Host+"/execute/"+function, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "cpanel "+c.account.User+":"+c.token)
	request.Header.Set("User-Agent", "cpanel_exporter/"+release)
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %w", errAccount, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 32<<20))
	if err != nil {
		return fmt.Errorf("%w: %w", errAccount, err)
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%w: cPanel turned the username or the API token away (HTTP %d)", errAccount, response.StatusCode)
	}

	var answer struct {
		Status int             `json:"status"`
		Errors []string        `json:"errors"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: this does not look like cPanel (HTTP %d)", errAccount, response.StatusCode)
	}
	if answer.Status != 1 {
		return fmt.Errorf("cPanel says %q", strings.Join(answer.Errors, " "))
	}
	return json.Unmarshal(answer.Data, data)
}
