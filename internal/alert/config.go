package alert

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/url"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

type config struct {
	Name     string `yaml:"name"`
	Language string `yaml:"language"`
	Email    *struct {
		Server       string   `yaml:"server"`
		User         string   `yaml:"user"`
		PasswordFile string   `yaml:"password_file"`
		From         string   `yaml:"from"`
		To           []string `yaml:"to"`
	} `yaml:"email"`
	Webhook *struct {
		URLFile    string `yaml:"url_file"`
		SecretFile string `yaml:"secret_file"`
	} `yaml:"webhook"`
	HeartbeatFile string `yaml:"heartbeat_file"`
}

// Load reads the configuration of alerts. readSecret reads a file that nobody
// else may read.
func Load(path string, readSecret func(string) (string, error), log *slog.Logger) (*Sender, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	wrong := func(format string, args ...any) (*Sender, error) {
		return nil, fmt.Errorf("%s: %w", path, fmt.Errorf(format, args...))
	}
	if c.Language == "" {
		c.Language = "tr"
	}
	texts, ok := languages[c.Language]
	if !ok {
		return wrong("the language must be tr or en")
	}
	c.Name = clean(c.Name)
	s := &Sender{Log: log}
	if e := c.Email; e != nil {
		out := &email{user: e.User, texts: texts, label: c.Name}
		if out.host, out.port, err = net.SplitHostPort(e.Server); err != nil || out.host == "" {
			return wrong("the server of email must be like smtp.example.com:587")
		}
		if out.from, err = mail.ParseAddress(e.From); err != nil {
			return wrong("from: %w", err)
		}
		for _, to := range e.To {
			address, err := mail.ParseAddress(to)
			if err != nil {
				return wrong("to: %w", err)
			}
			out.to = append(out.to, address)
		}
		if len(out.to) == 0 {
			return wrong("email needs at least one address in to")
		}
		if (e.User == "") != (e.PasswordFile == "") {
			return wrong("email needs user and password_file, or none of them")
		}
		if e.PasswordFile != "" {
			if out.password, err = readSecret(e.PasswordFile); err != nil {
				return nil, err
			}
		}
		s.Channels = append(s.Channels, out)
	}
	if w := c.Webhook; w != nil {
		out := &webhook{texts: texts, label: c.Name}
		if out.url, err = readURL(w.URLFile, readSecret); err != nil {
			return nil, err
		}
		if w.SecretFile != "" {
			secret, err := readSecret(w.SecretFile)
			if err != nil {
				return nil, err
			}
			if len(secret) < 16 {
				return wrong("the secret of the webhook is shorter than 16 characters")
			}
			out.secret = []byte(secret)
		}
		s.Channels = append(s.Channels, out)
	}
	if len(s.Channels) == 0 {
		return wrong("neither email nor webhook is set")
	}
	if c.HeartbeatFile != "" {
		if s.Heartbeat, err = readURL(c.HeartbeatFile, readSecret); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// readURL reads an address from a file, because it often is a secret itself.
func readURL(path string, readSecret func(string) (string, error)) (string, error) {
	if path == "" {
		return "", errors.New("the webhook needs url_file")
	}
	text, err := readSecret(path)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback()) {
		return "", fmt.Errorf("%s must hold an address that begins with https://", path)
	}
	return strings.TrimSpace(text), nil
}
