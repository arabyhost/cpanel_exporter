package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Config names the hosting accounts to watch.
type Config struct {
	Accounts map[string]*Account `yaml:"accounts"`
}

// Account is one cPanel account. Its name in the file becomes the label "account".
type Account struct {
	Host      string `yaml:"host"`       // the server's own name, or name:port
	User      string `yaml:"user"`       // the cPanel username
	TokenFile string `yaml:"token_file"` // a file that holds the API token
	TokenEnv  string `yaml:"token_env"`  // or an environment variable that holds it
	CAFile    string `yaml:"ca_file"`    // extra authorities, for a server with a certificate of its own
	Ignore    string `yaml:"ignore"`     // domains and mailboxes to leave out

	ignore *regexp.Regexp
}

// LoadConfig reads the file, and refuses what would only fail later.
func LoadConfig(path string) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	config := &Config{}
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(config); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(config.Accounts) == 0 {
		return nil, fmt.Errorf("%s: no accounts", path)
	}
	for name, account := range config.Accounts {
		if err := account.check(); err != nil {
			return nil, fmt.Errorf("%s: account %q: %w", path, name, err)
		}
	}
	return config, nil
}

func (a *Account) check() error {
	if a == nil || a.Host == "" || a.User == "" {
		return errors.New("host and user are required")
	}
	if strings.Contains(a.Host, "/") {
		return errors.New("host is a name such as server.example.com, not an address with https://")
	}
	if !strings.Contains(a.Host, ":") {
		a.Host += ":2083"
	}
	if (a.TokenFile == "") == (a.TokenEnv == "") {
		return errors.New("set either token_file or token_env")
	}
	if a.Ignore == "" {
		return nil
	}
	var err error
	a.ignore, err = regexp.Compile(a.Ignore)
	return err
}

// Token is read again for every round of questions, so a new token needs no restart.
func (a *Account) Token() (string, error) {
	token := os.Getenv(a.TokenEnv)
	if a.TokenFile != "" {
		content, err := os.ReadFile(a.TokenFile)
		if err != nil {
			return "", err
		}
		token = string(content)
	}
	if token = strings.TrimSpace(token); token == "" {
		return "", errors.New("the API token is empty")
	}
	return token, nil
}

// Ignored tells whether a domain or mailbox is left out.
func (a *Account) Ignored(name string) bool {
	return a.ignore != nil && a.ignore.MatchString(name)
}
