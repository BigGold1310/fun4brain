// Package mail builds plain-text e-mails and sends them over SMTP.
//
// Standard library only. It covers exactly what the contact form needs: one
// recipient, a Reply-To, a UTF-8 text body, and an authenticated SMTP
// connection that is always encrypted.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Message is one plain-text e-mail.
type Message struct {
	FromName string
	From     string
	To       string
	// ReplyTo is optional.
	ReplyToName string
	ReplyTo     string
	Subject     string
	Body        string
}

// Sender delivers a Message.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Build renders m as an RFC 5322 message with CRLF line endings.
//
// Every header value has CR and LF removed, so text typed into the contact
// form cannot add headers. Non-ASCII display names and subjects are
// Q-encoded; the body is quoted-printable UTF-8.
func Build(m Message, now time.Time) ([]byte, error) {
	from := address(m.FromName, m.From)
	to := address("", m.To)

	var b bytes.Buffer
	header := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }

	header("From", from)
	header("To", to)
	if m.ReplyTo != "" {
		header("Reply-To", address(m.ReplyToName, m.ReplyTo))
	}
	header("Subject", mime.QEncoding.Encode("utf-8", oneLine(m.Subject)))
	header("Date", now.Format(time.RFC1123Z))
	id, err := messageID(m.From)
	if err != nil {
		return nil, err
	}
	header("Message-ID", id)
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")

	body := strings.ReplaceAll(strings.ReplaceAll(m.Body, "\r\n", "\n"), "\n", "\r\n")
	qp := quotedprintable.NewWriter(&b)
	if _, err := qp.Write([]byte(body)); err != nil {
		return nil, err
	}
	if err := qp.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// address formats a single address; net/mail quotes and Q-encodes the name.
func address(name, addr string) string {
	return (&netmail.Address{Name: oneLine(name), Address: oneLine(addr)}).String()
}

// oneLine removes CR, LF and other control characters from a header value.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

func messageID(from string) (string, error) {
	domain := "localhost"
	if i := strings.LastIndexByte(from, '@'); i >= 0 {
		domain = from[i+1:]
	}
	var r [16]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", err
	}
	return "<" + hex.EncodeToString(r[:]) + "@" + oneLine(domain) + ">", nil
}

// SMTPSender sends through an authenticated SMTP server.
//
// With ImplicitTLS (port 465, as the old site used with mail.infomaniak.com)
// the connection is TLS from the start; otherwise the server must offer
// STARTTLS. Credentials are never sent unencrypted.
type SMTPSender struct {
	Host        string
	Port        int
	ImplicitTLS bool
	Username    string
	Password    string
	// Timeout bounds the whole exchange. Zero means 15 seconds.
	Timeout time.Duration

	// TLSConfig is nil in production (verify Host against the system
	// roots); tests set it to trust their own certificate.
	TLSConfig *tls.Config
}

// Send delivers m.
func (s *SMTPSender) Send(ctx context.Context, m Message) error {
	timeout := s.Timeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	msg, err := Build(m, time.Now())
	if err != nil {
		return fmt.Errorf("mail: build: %w", err)
	}

	tlsCfg := s.TLSConfig
	if tlsCfg == nil {
		tlsCfg = &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))

	var conn net.Conn
	if s.ImplicitTLS {
		conn, err = (&tls.Dialer{Config: tlsCfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("mail: connect %s: %w", addr, err)
	}
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return fmt.Errorf("mail: set deadline: %w", err)
	}

	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mail: greeting: %w", err)
	}
	defer func() { _ = c.Close() }()

	if !s.ImplicitTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("mail: server does not offer STARTTLS; refusing to send credentials in clear text")
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("mail: starttls: %w", err)
		}
	}

	if err := c.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
		return fmt.Errorf("mail: auth: %w", err)
	}
	if err := c.Mail(m.From); err != nil {
		return fmt.Errorf("mail: MAIL FROM: %w", err)
	}
	if err := c.Rcpt(m.To); err != nil {
		return fmt.Errorf("mail: RCPT TO: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mail: DATA: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("mail: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: end of data: %w", err)
	}
	return c.Quit()
}

// LogSender writes messages to a logger instead of sending them. It is used
// in development when no SMTP server is configured, so the contact form can
// be tried locally.
type LogSender struct {
	Log interface {
		InfoContext(ctx context.Context, msg string, args ...any)
	}
}

// Send logs m.
func (s LogSender) Send(ctx context.Context, m Message) error {
	s.Log.InfoContext(ctx, "contact form: mail NOT sent (dev, no SMTP_HOST)",
		"from", m.From, "to", m.To, "reply_to", m.ReplyTo, "subject", m.Subject, "body", m.Body)
	return nil
}
