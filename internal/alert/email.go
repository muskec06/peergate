package alert

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

type email struct {
	host, port     string
	user, password string
	from           *mail.Address
	to             []*mail.Address
	texts          texts
	label          string
	roots          *x509.CertPool // nil for those of the system
}

func (e *email) Name() string { return "email" }

// Send never talks to a server without TLS: port 465 begins with it, all others
// have to offer STARTTLS.
func (e *email) Send(ctx context.Context, m Message) error {
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", net.JoinHostPort(e.host, e.port))
	if err != nil {
		return err
	}
	defer conn.Close()
	// Also ends a conversation that hangs.
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	config := &tls.Config{ServerName: e.host, RootCAs: e.roots}
	if e.port == "465" {
		conn = tls.Client(conn, config)
	}
	c, err := smtp.NewClient(conn, e.host)
	if err != nil {
		return err
	}
	defer c.Close()
	if e.port != "465" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer TLS")
		}
		if err := c.StartTLS(config); err != nil {
			return err
		}
	}
	if e.user != "" {
		if err := c.Auth(smtp.PlainAuth("", e.user, e.password, e.host)); err != nil {
			return fmt.Errorf("the mail server does not accept the login: %w", err)
		}
	}
	if err := c.Mail(e.from.Address); err != nil {
		return err
	}
	// One closed mailbox must not keep the message from all others.
	var refused []error
	for _, to := range e.to {
		if err := c.Rcpt(to.Address); err != nil {
			refused = append(refused, fmt.Errorf("%s: %w", to.Address, err))
		}
	}
	if len(refused) == len(e.to) {
		return errors.Join(refused...)
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(e.message(m)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	c.Quit() // the message is accepted already
	if len(refused) > 0 {
		return &RefusedError{errors.Join(refused...)}
	}
	return nil
}

func (e *email) message(m Message) []byte {
	subject, text := e.texts.write(e.label, m)
	var to []string
	for _, a := range e.to {
		to = append(to, a.String())
	}
	_, domain, _ := strings.Cut(e.from.Address, "@")
	var out bytes.Buffer
	for _, h := range [][2]string{
		{"From", e.from.String()},
		{"To", strings.Join(to, ", ")},
		{"Subject", mime.QEncoding.Encode("utf-8", subject)},
		{"Date", m.Time.Format(time.RFC1123Z)},
		{"Message-ID", "<" + rand.Text() + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "base64"},
	} {
		fmt.Fprintf(&out, "%s: %s\r\n", h[0], h[1])
	}
	out.WriteString("\r\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(text, "\n", "\r\n")))
	for len(encoded) > 76 {
		out.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	out.WriteString(encoded + "\r\n")
	return out.Bytes()
}
