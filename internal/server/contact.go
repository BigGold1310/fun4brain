package server

// The contact form on /kontakt/.
//
// The old site used Divi's contact form with the same five fields, a math
// captcha and the WP Armour honeypot plugin, which needed JavaScript. This
// one works without JavaScript and without cookies:
//
//   - a honeypot field that people never see and bots tend to fill in;
//   - a signed timestamp: a form sent back within minFillTime is treated as a
//     bot, one older than maxFormAge is shown again to be re-sent;
//   - an in-memory rate limit per client IP and in total.
//
// A caught bot gets the same redirect as a real sender, so it learns nothing.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	netmail "net/mail"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/BigGold1310/fun4brain.ch/internal/mail"
)

const (
	// minFillTime is the least time a person needs to fill in the form.
	minFillTime = 3 * time.Second
	// maxFormAge is how long a rendered form stays valid.
	maxFormAge = 2 * time.Hour
	// maxFormBytes caps the request body.
	maxFormBytes = 32 << 10

	// Rate limits, per fixed window.
	rateWindow    = time.Hour
	ratePerClient = 5
	rateTotal     = 50

	// honeypotField is the name of the field people never see.
	honeypotField = "website"
	// tokenField carries the signed timestamp.
	tokenField = "t"
	// sentParam marks the redirect after a successful send.
	sentParam = "gesendet"
	// contactFormAnchor is the id of the form section. The form posts to it
	// and the redirect points at it, so the browser scrolls to the error
	// summary or the confirmation without JavaScript.
	contactFormAnchor = "kontaktformular"
)

// contactField describes one visible input. The labels are the old Divi
// form's labels, verbatim.
type contactField struct {
	Name         string
	Label        string
	Type         string
	Autocomplete string
	MaxLen       int
	Multiline    bool
	Missing      string
}

var contactFields = []contactField{
	{Name: "vorname", Type: "text", Autocomplete: "given-name", Label: "Vorname", MaxLen: 100, Missing: "Bitte geben Sie Ihren Vornamen ein."},
	{Name: "name", Type: "text", Autocomplete: "family-name", Label: "Name", MaxLen: 100, Missing: "Bitte geben Sie Ihren Namen ein."},
	{Name: "email", Type: "email", Autocomplete: "email", Label: "E-Mail-Adresse", MaxLen: 254, Missing: "Bitte geben Sie Ihre E-Mail-Adresse ein."},
	{Name: "betreff", Type: "text", Autocomplete: "off", Label: "Betreff", MaxLen: 200, Missing: "Bitte geben Sie einen Betreff ein."},
	{Name: "nachricht", Type: "", Autocomplete: "off", Label: "Nachricht", MaxLen: 5000, Multiline: true, Missing: "Bitte schreiben Sie eine Nachricht."},
}

// FieldError is one entry in the error summary above the form.
type FieldError struct {
	Field   string
	Label   string
	Message string
}

// ContactForm is the form state the Kontakt template renders.
type ContactForm struct {
	// Values holds what the visitor typed, so a failed submit keeps it.
	Values map[string]string
	// Errors maps a field name to its message.
	Errors map[string]string
	// ErrorList is Errors in form order, for the summary.
	ErrorList []FieldError
	// FormError is a message about the whole form (rate limit, SMTP
	// failure, expired form).
	FormError string
	// Token is the signed timestamp for the hidden field.
	Token string
	// Sent shows the confirmation instead of the form.
	Sent bool
}

// FieldView is the argument of the "form-field" partial.
type FieldView struct {
	Name         string
	Label        string
	Type         string
	Autocomplete string
	MaxLen       int
	Multiline    bool
	Value        string
	Error        string
}

// Field returns everything the template needs to render one input.
func (f *ContactForm) Field(name string) (FieldView, error) {
	for _, fd := range contactFields {
		if fd.Name != name {
			continue
		}
		return FieldView{
			Name:         fd.Name,
			Label:        fd.Label,
			Type:         fd.Type,
			Autocomplete: fd.Autocomplete,
			MaxLen:       fd.MaxLen,
			Multiline:    fd.Multiline,
			Value:        f.Values[fd.Name],
			Error:        f.Errors[fd.Name],
		}, nil
	}
	return FieldView{}, fmt.Errorf("contact form: unknown field %q", name)
}

// contactFormHandler holds the contact form's dependencies.
type contactFormHandler struct {
	sender  mail.Sender
	from    string
	name    string
	to      string
	secret  []byte
	now     func() time.Time
	limiter *rateLimiter
}

func newContactFormHandler(sender mail.Sender, from, fromName, to, secret string, now func() time.Time) (*contactFormHandler, error) {
	key := []byte(secret)
	if len(key) == 0 {
		// A key per process: forms rendered before a restart are shown
		// again with a request to re-send, nothing is lost.
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, fmt.Errorf("server: form secret: %w", err)
		}
	}
	return &contactFormHandler{
		sender:  sender,
		from:    from,
		name:    fromName,
		to:      to,
		secret:  key,
		now:     now,
		limiter: newRateLimiter(rateWindow, ratePerClient, rateTotal),
	}, nil
}

// newForm returns an empty form with a fresh token.
func (h *contactFormHandler) newForm() *ContactForm {
	return &ContactForm{
		Values: map[string]string{},
		Errors: map[string]string{},
		Token:  h.token(h.now()),
	}
}

// --- token ----------------------------------------------------------------

func (h *contactFormHandler) sign(ts string) string {
	m := hmac.New(sha256.New, h.secret)
	m.Write([]byte("kontakt:" + ts))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (h *contactFormHandler) token(t time.Time) string {
	ts := strconv.FormatInt(t.Unix(), 10)
	return ts + "." + h.sign(ts)
}

var (
	errTokenInvalid = errors.New("token invalid or expired")
	errTooFast      = errors.New("form sent back too fast")
)

// checkToken verifies the signature and the age of the form.
func (h *contactFormHandler) checkToken(tok string) error {
	ts, sig, ok := strings.Cut(tok, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(h.sign(ts))) {
		return errTokenInvalid
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return errTokenInvalid
	}
	age := h.now().Sub(time.Unix(unix, 0))
	switch {
	case age < minFillTime:
		return errTooFast
	case age > maxFormAge:
		return errTokenInvalid
	}
	return nil
}

// --- validation -----------------------------------------------------------

// validate fills f.Values from the request and records errors.
func validate(f *ContactForm, r *http.Request) {
	for _, fd := range contactFields {
		raw := r.PostForm.Get(fd.Name)
		v := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
		f.Values[fd.Name] = v

		var msg string
		switch {
		case !utf8.ValidString(v):
			msg = "Bitte verwenden Sie nur gewöhnlichen Text."
		case v == "":
			msg = fd.Missing
		case utf8.RuneCountInString(v) > fd.MaxLen:
			msg = fmt.Sprintf("Bitte kürzen Sie auf höchstens %d Zeichen.", fd.MaxLen)
		case hasControl(v, fd.Multiline):
			if fd.Multiline {
				msg = "Bitte verwenden Sie nur gewöhnlichen Text."
			} else {
				msg = "Bitte ohne Zeilenumbruch."
			}
		case fd.Name == "email" && !validEmail(v):
			msg = "Bitte geben Sie eine gültige E-Mail-Adresse ein, zum Beispiel name@beispiel.ch."
		}
		if msg != "" {
			f.Errors[fd.Name] = msg
			f.ErrorList = append(f.ErrorList, FieldError{Field: fd.Name, Label: fd.Label, Message: msg})
		}
	}
}

// hasControl reports control characters; newlines and tabs are allowed in
// multi-line fields.
func hasControl(s string, multiline bool) bool {
	for _, r := range s {
		if multiline && (r == '\n' || r == '\t') {
			continue
		}
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func validEmail(v string) bool {
	a, err := netmail.ParseAddress(v)
	if err != nil || a.Name != "" || a.Address != v {
		return false
	}
	_, domain, _ := strings.Cut(v, "@")
	return strings.Contains(domain, ".")
}

// --- rate limit -----------------------------------------------------------

// rateLimiter counts sends per client and in total within a fixed window.
// Memory is bounded: the whole map is dropped when the window rolls over.
type rateLimiter struct {
	mu        sync.Mutex
	window    time.Duration
	perClient int
	total     int
	start     time.Time
	counts    map[string]int
	sum       int
}

func newRateLimiter(window time.Duration, perClient, total int) *rateLimiter {
	return &rateLimiter{window: window, perClient: perClient, total: total, counts: map[string]int{}}
}

// allow records one send for client and reports whether it is within limits.
func (l *rateLimiter) allow(client string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.start) >= l.window {
		l.start, l.counts, l.sum = now, map[string]int{}, 0
	}
	if l.sum >= l.total || l.counts[client] >= l.perClient {
		return false
	}
	l.counts[client]++
	l.sum++
	return true
}

// clientIP is the TCP peer address. Behind a reverse proxy this is the
// proxy, so the per-client limit then acts as a second global limit.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// --- handler --------------------------------------------------------------

// handleKontaktPost receives the contact form.
func (s *Server) handleKontaktPost(w http.ResponseWriter, r *http.Request) {
	h := s.contact
	ctx := r.Context()
	sentURL := s.kontaktPage().Path + "?" + sentParam + "=1#" + contactFormAnchor

	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		s.log.InfoContext(ctx, "contact form: unreadable body", "error", err)
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	f := h.newForm()
	validate(f, r)

	if r.PostForm.Get(honeypotField) != "" {
		s.log.InfoContext(ctx, "contact form: honeypot filled, dropped", "ip", clientIP(r))
		http.Redirect(w, r, sentURL, http.StatusSeeOther)
		return
	}
	switch err := h.checkToken(r.PostForm.Get(tokenField)); {
	case errors.Is(err, errTooFast):
		s.log.InfoContext(ctx, "contact form: sent back too fast, dropped", "ip", clientIP(r))
		http.Redirect(w, r, sentURL, http.StatusSeeOther)
		return
	case err != nil:
		// Most likely a form left open for hours, or one rendered before a
		// restart. Show it again with the values so the person can re-send.
		s.log.InfoContext(ctx, "contact form: token rejected", "ip", clientIP(r))
		f.FormError = "Das Formular war zu lange geöffnet. Bitte prüfen Sie Ihre Angaben und senden Sie es noch einmal."
		s.renderKontakt(w, r, http.StatusUnprocessableEntity, f)
		return
	}

	if len(f.ErrorList) > 0 {
		s.renderKontakt(w, r, http.StatusUnprocessableEntity, f)
		return
	}

	if !h.limiter.allow(clientIP(r), h.now()) {
		s.log.WarnContext(ctx, "contact form: rate limit reached", "ip", clientIP(r))
		f.FormError = "Es wurden gerade viele Nachrichten gesendet. Bitte versuchen Sie es später noch einmal oder schreiben Sie direkt an " + Contact.Email + "."
		s.renderKontakt(w, r, http.StatusTooManyRequests, f)
		return
	}

	v := f.Values
	msg := mail.Message{
		FromName:    h.name,
		From:        h.from,
		To:          h.to,
		ReplyToName: v["vorname"] + " " + v["name"],
		ReplyTo:     v["email"],
		Subject:     "Kontaktformular: " + v["betreff"],
		Body: "Neue Nachricht über das Kontaktformular auf fun4brain.ch\n\n" +
			"Vorname: " + v["vorname"] + "\n" +
			"Name: " + v["name"] + "\n" +
			"E-Mail-Adresse: " + v["email"] + "\n" +
			"Betreff: " + v["betreff"] + "\n\n" +
			"Nachricht:\n" + v["nachricht"] + "\n\n" +
			"-- \nAntworten Sie direkt auf diese E-Mail, um " + v["vorname"] + " " + v["name"] + " zu schreiben.\n" +
			"IP-Adresse: " + clientIP(r) + "\n",
	}
	if err := h.sender.Send(ctx, msg); err != nil {
		s.log.ErrorContext(ctx, "contact form: send failed", "error", err)
		f.FormError = "Ihre Nachricht konnte leider nicht gesendet werden. Bitte versuchen Sie es später noch einmal oder schreiben Sie direkt an " + Contact.Email + "."
		s.renderKontakt(w, r, http.StatusBadGateway, f)
		return
	}

	s.log.InfoContext(ctx, "contact form: message sent")
	http.Redirect(w, r, sentURL, http.StatusSeeOther)
}

// renderKontakt renders the Kontakt page with the given form state.
func (s *Server) renderKontakt(w http.ResponseWriter, r *http.Request, status int, f *ContactForm) {
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, r, status, "kontakt", KontaktData{
		PageData: s.pageData(s.kontaktPage()),
		Contact:  Contact,
		Form:     f,
	})
}

// kontaktPage looks up the Kontakt entry of the page table.
func (s *Server) kontaktPage() Page {
	for _, p := range s.pages {
		if p.Template == "kontakt" {
			return p
		}
	}
	panic("server: no kontakt page in the page table")
}
