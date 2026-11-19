package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BigGold1310/fun4brain.ch/internal/config"
	"github.com/BigGold1310/fun4brain.ch/internal/mail"
)

// fakeSender records messages instead of sending them.
type fakeSender struct {
	mu   sync.Mutex
	msgs []mail.Message
	err  error
}

func (f *fakeSender) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.msgs = append(f.msgs, m)
	return nil
}

func (f *fakeSender) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.msgs)
}

// clock is a settable time source.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type contactEnv struct {
	srv    *Server
	sender *fakeSender
	clock  *clock
}

func newContactServer(t *testing.T) contactEnv {
	t.Helper()
	cfg := config.Config{
		Addr:    "127.0.0.1:0",
		BaseURL: testBaseURL,
		Env:     config.EnvProd,
		Mail: config.Mail{
			SMTPPort:   465,
			From:       "contact@fun4brain.ch",
			FromName:   "Fun4Brain",
			To:         "inbox@example.com",
			FormSecret: "test-secret",
		},
	}
	sender := &fakeSender{}
	clk := &clock{t: time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)}
	srv, err := New(cfg, slog.New(slog.DiscardHandler), WithSender(sender), WithClock(clk.now))
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	return contactEnv{srv: srv, sender: sender, clock: clk}
}

var tokenRe = regexp.MustCompile(`name="t" value="([^"]+)"`)

// freshToken loads the Kontakt page and returns its form token.
func (e contactEnv) freshToken(t *testing.T) string {
	t.Helper()
	resp := get(t, e.srv, "/kontakt/")
	m := tokenRe.FindStringSubmatch(resp.Body)
	if m == nil {
		t.Fatalf("no token in Kontakt page")
	}
	return m[1]
}

func validForm(token string) url.Values {
	return url.Values{
		"t":         {token},
		"vorname":   {"Jürg"},
		"name":      {"Müller"},
		"email":     {"juerg@example.com"},
		"betreff":   {"Eselspiel bestellen"},
		"nachricht": {"Grüezi\r\nIch hätte gerne zwei Eselspiele."},
		"website":   {""},
	}
}

func (e contactEnv) post(t *testing.T, form url.Values) response {
	t.Helper()
	return e.postFrom(t, form, "192.0.2.1:1234")
}

func (e contactEnv) postFrom(t *testing.T, form url.Values, remote string) response {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/kontakt/", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = remote
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	res := rec.Result()
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	return response{Status: res.StatusCode, Header: res.Header, Body: string(b)}
}

func TestKontaktShowsFormWhenMailEnabled(t *testing.T) {
	e := newContactServer(t)
	resp := get(t, e.srv, "/kontakt/")
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d", resp.Status)
	}
	for _, want := range []string{`<form method="post" action="/kontakt/#kontaktformular"`, `name="website"`, `name="t"`, "mailto:contact@fun4brain.ch"} {
		if !strings.Contains(resp.Body, want) {
			t.Errorf("Kontakt page lacks %q", want)
		}
	}
	for _, label := range []string{"Vorname", "Name", "E-Mail-Adresse", "Betreff", "Nachricht"} {
		if !strings.Contains(resp.Body, ">"+label+"</label>") {
			t.Errorf("missing label %q", label)
		}
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
}

func TestKontaktWithoutMailHasNoForm(t *testing.T) {
	srv := newTestServer(t)
	if body := get(t, srv, "/kontakt/").Body; strings.Contains(body, "<form") {
		t.Error("form rendered although mail is off")
	}
	if resp := do(t, srv, http.MethodPost, "/kontakt/"); resp.Status != http.StatusMethodNotAllowed {
		t.Errorf("POST with mail off: status = %d, want 405", resp.Status)
	}
}

func TestContactFormSends(t *testing.T) {
	e := newContactServer(t)
	tok := e.freshToken(t)
	e.clock.add(10 * time.Second)

	resp := e.post(t, validForm(tok))
	if resp.Status != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303\n%s", resp.Status, resp.Body)
	}
	if loc := resp.Header.Get("Location"); loc != "/kontakt/?gesendet=1#kontaktformular" {
		t.Errorf("Location = %q", loc)
	}
	if e.sender.count() != 1 {
		t.Fatalf("sent %d messages, want 1", e.sender.count())
	}
	m := e.sender.msgs[0]
	if m.From != "contact@fun4brain.ch" || m.To != "inbox@example.com" || m.ReplyTo != "juerg@example.com" {
		t.Errorf("addresses: %+v", m)
	}
	if m.Subject != "Kontaktformular: Eselspiel bestellen" {
		t.Errorf("Subject = %q", m.Subject)
	}
	if !strings.Contains(m.Body, "Ich hätte gerne zwei Eselspiele.") || !strings.Contains(m.Body, "Vorname: Jürg") {
		t.Errorf("Body = %q", m.Body)
	}

	confirm := get(t, e.srv, "/kontakt/?gesendet=1")
	if !strings.Contains(confirm.Body, "Vielen Dank für Ihre Nachricht.") || strings.Contains(confirm.Body, "<form") {
		t.Error("confirmation page wrong")
	}
	if !strings.Contains(confirm.Body, `rel="canonical" href="https://fun4brain.ch/kontakt/"`) {
		t.Error("confirmation page canonical is not /kontakt/")
	}
}

func TestContactFormHoneypotDropsSilently(t *testing.T) {
	e := newContactServer(t)
	tok := e.freshToken(t)
	e.clock.add(10 * time.Second)
	f := validForm(tok)
	f.Set("website", "https://spam.example")

	resp := e.post(t, f)
	if resp.Status != http.StatusSeeOther {
		t.Errorf("status = %d, want 303 (pretend success)", resp.Status)
	}
	if e.sender.count() != 0 {
		t.Error("honeypot submission was sent")
	}
}

func TestContactFormTooFastDropsSilently(t *testing.T) {
	e := newContactServer(t)
	tok := e.freshToken(t)
	e.clock.add(time.Second)

	if resp := e.post(t, validForm(tok)); resp.Status != http.StatusSeeOther {
		t.Errorf("status = %d, want 303", resp.Status)
	}
	if e.sender.count() != 0 {
		t.Error("too-fast submission was sent")
	}
}

func TestContactFormBadTokenAsksToResend(t *testing.T) {
	for name, mutate := range map[string]func(e contactEnv, f url.Values){
		"missing":  func(_ contactEnv, f url.Values) { f.Del("t") },
		"tampered": func(_ contactEnv, f url.Values) { f.Set("t", "1700000000.AAAA") },
		"expired":  func(e contactEnv, _ url.Values) { e.clock.add(3 * time.Hour) },
	} {
		t.Run(name, func(t *testing.T) {
			e := newContactServer(t)
			f := validForm(e.freshToken(t))
			e.clock.add(10 * time.Second)
			mutate(e, f)

			resp := e.post(t, f)
			if resp.Status != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422", resp.Status)
			}
			if e.sender.count() != 0 {
				t.Error("message sent with a bad token")
			}
			if !strings.Contains(resp.Body, "zu lange geöffnet") || !strings.Contains(resp.Body, `value="Jürg"`) {
				t.Error("form not re-shown with values and an explanation")
			}
		})
	}
}

func TestContactFormValidation(t *testing.T) {
	e := newContactServer(t)
	f := validForm(e.freshToken(t))
	e.clock.add(10 * time.Second)
	f.Set("email", "keine-adresse")
	f.Set("betreff", "Zeile\neins")
	f.Set("nachricht", "")

	resp := e.post(t, f)
	if resp.Status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", resp.Status)
	}
	if e.sender.count() != 0 {
		t.Error("invalid form was sent")
	}
	for _, want := range []string{
		`value="keine-adresse"`,
		`id="f-email-error"`,
		`id="f-betreff-error"`,
		`id="f-nachricht-error"`,
		`href="#f-email"`,
		"Bitte schreiben Sie eine Nachricht.",
	} {
		if !strings.Contains(resp.Body, want) {
			t.Errorf("response lacks %q", want)
		}
	}
	if n := strings.Count(resp.Body, `aria-invalid="true"`); n != 3 {
		t.Errorf("aria-invalid count = %d, want 3", n)
	}
	if n := strings.Count(resp.Body, "<h1"); n != 1 {
		t.Errorf("<h1> count = %d, want 1", n)
	}
}

func TestContactFormEscapesInput(t *testing.T) {
	e := newContactServer(t)
	f := validForm(e.freshToken(t))
	e.clock.add(10 * time.Second)
	f.Set("vorname", `"><script>alert(1)</script>`)
	f.Set("email", "")

	resp := e.post(t, f)
	if strings.Contains(resp.Body, "<script>alert(1)") {
		t.Error("input rendered unescaped")
	}
}

func TestContactFormRateLimit(t *testing.T) {
	e := newContactServer(t)
	for i := range ratePerClient {
		f := validForm(e.freshToken(t))
		e.clock.add(10 * time.Second)
		if resp := e.post(t, f); resp.Status != http.StatusSeeOther {
			t.Fatalf("send %d: status = %d", i+1, resp.Status)
		}
	}
	f := validForm(e.freshToken(t))
	e.clock.add(10 * time.Second)
	resp := e.post(t, f)
	if resp.Status != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429", resp.Status)
	}
	if e.sender.count() != ratePerClient {
		t.Errorf("sent %d, want %d", e.sender.count(), ratePerClient)
	}
	// Another client is still allowed.
	if resp := e.postFrom(t, f, "198.51.100.7:4321"); resp.Status != http.StatusSeeOther {
		t.Errorf("other client: status = %d, want 303", resp.Status)
	}
	// After the window the first client may send again.
	e.clock.add(rateWindow)
	f = validForm(e.freshToken(t))
	e.clock.add(10 * time.Second)
	if resp := e.post(t, f); resp.Status != http.StatusSeeOther {
		t.Errorf("after window: status = %d, want 303", resp.Status)
	}
}

func TestContactFormSendFailure(t *testing.T) {
	e := newContactServer(t)
	e.sender.err = errors.New("smtp down")
	f := validForm(e.freshToken(t))
	e.clock.add(10 * time.Second)

	resp := e.post(t, f)
	if resp.Status != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", resp.Status)
	}
	if !strings.Contains(resp.Body, "konnte leider nicht gesendet werden") || !strings.Contains(resp.Body, "Ich hätte gerne") {
		t.Error("failure not explained or values lost")
	}
}

func TestContactFormRejectsHugeBody(t *testing.T) {
	e := newContactServer(t)
	f := validForm(e.freshToken(t))
	e.clock.add(10 * time.Second)
	f.Set("nachricht", strings.Repeat("a", maxFormBytes+1))
	if resp := e.post(t, f); resp.Status != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", resp.Status)
	}
	if e.sender.count() != 0 {
		t.Error("oversized form was sent")
	}
}

func TestKontaktFormInDevWithoutSMTPLogsInstead(t *testing.T) {
	t.Chdir("../..") // ENV=dev reads ./web from the repository root
	cfg := config.Config{Addr: "127.0.0.1:0", BaseURL: testBaseURL, Env: config.EnvDev}
	srv, err := New(cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	if body := get(t, srv, "/kontakt/").Body; !strings.Contains(body, "<form") {
		t.Error("dev without SMTP_HOST shows no form")
	}
}
