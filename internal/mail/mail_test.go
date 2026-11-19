package mail

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"mime"
	"net"
	netmail "net/mail"
	"strconv"
	"strings"
	"testing"
	"time"
)

var testTime = time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)

func parse(t *testing.T, raw []byte) *netmail.Message {
	t.Helper()
	msg, err := netmail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("ReadMessage: %v\n%s", err, raw)
	}
	return msg
}

func TestBuildHeadersAndBody(t *testing.T) {
	raw, err := Build(Message{
		FromName:    "Fun4Brain",
		From:        "contact@fun4brain.ch",
		To:          "contact@fun4brain.ch",
		ReplyToName: "Jürg Müller",
		ReplyTo:     "juerg@example.com",
		Subject:     "Frage zum Eselspiel – Grösse?",
		Body:        "Grüezi\nWie gross ist die Schachtel?\n",
	}, testTime)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "\n") && !strings.Contains(string(raw), "\r\n") {
		t.Error("message does not use CRLF")
	}

	msg := parse(t, raw)
	dec := new(mime.WordDecoder)
	subj, err := dec.DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || subj != "Frage zum Eselspiel – Grösse?" {
		t.Errorf("Subject = %q (%v)", subj, err)
	}
	rt, err := netmail.ParseAddress(msg.Header.Get("Reply-To"))
	if err != nil || rt.Name != "Jürg Müller" || rt.Address != "juerg@example.com" {
		t.Errorf("Reply-To = %+v (%v)", rt, err)
	}
	if got := msg.Header.Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if !strings.HasSuffix(msg.Header.Get("Message-ID"), "@fun4brain.ch>") {
		t.Errorf("Message-ID = %q", msg.Header.Get("Message-ID"))
	}
	body, _ := io.ReadAll(msg.Body)
	if !strings.Contains(string(body), "Gr=C3=BCezi\r\n") {
		t.Errorf("body not quoted-printable with CRLF:\n%s", body)
	}
}

func TestBuildStripsHeaderInjection(t *testing.T) {
	raw, err := Build(Message{
		From:        "contact@fun4brain.ch",
		To:          "contact@fun4brain.ch",
		ReplyToName: "x\r\nBcc: victim@example.com",
		ReplyTo:     "a@example.com",
		Subject:     "Hallo\r\nBcc: victim@example.com",
	}, testTime)
	if err != nil {
		t.Fatal(err)
	}
	msg := parse(t, raw)
	if bcc := msg.Header.Get("Bcc"); bcc != "" {
		t.Fatalf("injected Bcc header: %q", bcc)
	}
	for _, line := range strings.Split(string(raw), "\r\n") {
		if strings.HasPrefix(strings.ToLower(line), "bcc:") {
			t.Fatalf("injected header line %q", line)
		}
	}
}

// --- SMTP against a fake server -------------------------------------------

type fakeSMTP struct {
	ln       net.Listener
	received chan string
	auth     chan string
}

// startFakeSMTP runs a minimal implicit-TLS SMTP server for one session.
func startFakeSMTP(t *testing.T) (*fakeSMTP, *tls.Config) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		DNSNames:     []string{"localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(cert)

	srvCfg := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", srvCfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	f := &fakeSMTP{ln: ln, received: make(chan string, 1), auth: make(chan string, 1)}
	go f.serve()
	return f, &tls.Config{RootCAs: pool, ServerName: "localhost"}
}

func (f *fakeSMTP) serve() {
	conn, err := f.ln.Accept()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	r := bufio.NewReader(conn)
	say := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }

	say("220 localhost ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"):
			say("250-localhost")
			say("250 AUTH PLAIN")
		case strings.HasPrefix(cmd, "AUTH PLAIN"):
			f.auth <- strings.TrimSpace(line[len("AUTH PLAIN"):])
			say("235 ok")
		case strings.HasPrefix(cmd, "MAIL FROM"), strings.HasPrefix(cmd, "RCPT TO"):
			say("250 ok")
		case cmd == "DATA":
			say("354 go ahead")
			var data strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				data.WriteString(l)
			}
			f.received <- data.String()
			say("250 queued")
		case cmd == "QUIT":
			say("221 bye")
			return
		default:
			say("502 unknown")
		}
	}
}

func TestSMTPSenderImplicitTLS(t *testing.T) {
	srv, clientTLS := startFakeSMTP(t)
	p := listenPort(t, srv.ln)

	s := &SMTPSender{
		Host:        "localhost",
		Port:        p,
		ImplicitTLS: true,
		Username:    "contact@fun4brain.ch",
		Password:    "pw",
		TLSConfig:   clientTLS,
		Timeout:     5 * time.Second,
	}
	err := s.Send(context.Background(), Message{
		From: "contact@fun4brain.ch", To: "contact@fun4brain.ch",
		Subject: "Test", Body: "Hallo",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if a := <-srv.auth; a == "" {
		t.Error("no AUTH PLAIN credentials sent")
	}
	if got := <-srv.received; !strings.Contains(got, "Subject: Test") {
		t.Errorf("server received:\n%s", got)
	}
}

func TestSMTPSenderRefusesPlainTextAuth(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		r := bufio.NewReader(conn)
		_, _ = io.WriteString(conn, "220 localhost ESMTP\r\n")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if strings.HasPrefix(strings.ToUpper(line), "EHLO") {
				_, _ = io.WriteString(conn, "250-localhost\r\n250 AUTH PLAIN\r\n")
				continue
			}
			if strings.HasPrefix(strings.ToUpper(line), "AUTH") {
				t.Error("credentials sent over a plain-text connection")
			}
			_, _ = io.WriteString(conn, "221 bye\r\n")
			return
		}
	}()

	p := listenPort(t, ln)
	s := &SMTPSender{Host: "127.0.0.1", Port: p, Username: "u", Password: "pw", Timeout: 5 * time.Second}
	if err := s.Send(context.Background(), Message{From: "a@example.com", To: "b@example.com"}); err == nil {
		t.Fatal("Send succeeded without STARTTLS")
	}
}

func listenPort(t *testing.T, ln net.Listener) int {
	t.Helper()
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	p, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
