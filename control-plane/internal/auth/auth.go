// Package auth implements passwordless (magic-link) login and cookie
// sessions. Passwordless is a deliberate MVP choice: no password storage,
// no reset flows, no bcrypt tuning — the email inbox is the identity proof,
// and it can be swapped for OAuth later without touching the session model.
//
// Tokens are stored hashed (SHA-256): a leaked database does not yield
// usable sessions or login links.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/acenasir/tepsijash/control-plane/internal/config"
	"github.com/acenasir/tepsijash/control-plane/internal/store"
)

const (
	SessionCookie = "tepsi_session"
	linkTTL       = 15 * time.Minute
	sessionTTL    = 30 * 24 * time.Hour
)

type Auth struct {
	cfg   *config.Config
	store *store.Store
	log   *slog.Logger
}

func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Auth {
	return &Auth{cfg: cfg, store: st, log: log}
}

func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(b)
}

func HashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// RequestLink validates the email, stores a hashed one-time token, and sends
// (or logs, in dev) the login link. It intentionally does not reveal whether
// the address is already registered.
func (a *Auth) RequestLink(ctx context.Context, email string) error {
	addr, err := mail.ParseAddress(email)
	if err != nil {
		return fmt.Errorf("invalid email address")
	}
	token := newToken()
	if err := a.store.CreateLoginToken(ctx, HashToken(token), addr.Address, time.Now().Add(linkTTL)); err != nil {
		return err
	}
	link := a.cfg.ControlPlaneURL + "/auth/verify?token=" + token
	if a.cfg.SMTPHost == "" {
		a.log.Info("DEV MODE: magic link (configure TEPSI_SMTP_HOST to email instead)", "email", addr.Address, "link", link)
		return nil
	}
	return a.sendMail(addr.Address, link)
}

func (a *Auth) sendMail(to, link string) error {
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: Your Tepsijash login link\r\n\r\n"+
		"Click to log in (valid for 15 minutes):\r\n\r\n%s\r\n", a.cfg.MailFrom, to, link)
	addr := fmt.Sprintf("%s:%d", a.cfg.SMTPHost, a.cfg.SMTPPort)
	var auth smtp.Auth
	if a.cfg.SMTPUser != "" {
		auth = smtp.PlainAuth("", a.cfg.SMTPUser, a.cfg.SMTPPass, a.cfg.SMTPHost)
	}
	return smtp.SendMail(addr, auth, a.cfg.MailFrom, []string{to}, []byte(msg))
}

// Verify consumes a login token, upserts the user, and returns a session
// token to be set as a cookie.
func (a *Auth) Verify(ctx context.Context, token string) (string, *store.User, error) {
	email, err := a.store.ConsumeLoginToken(ctx, HashToken(token))
	if err != nil {
		return "", nil, fmt.Errorf("login link is invalid or expired")
	}
	user, err := a.store.UpsertUserByEmail(ctx, email)
	if err != nil {
		return "", nil, err
	}
	session := newToken()
	if err := a.store.CreateSession(ctx, HashToken(session), user.ID, time.Now().Add(sessionTTL)); err != nil {
		return "", nil, err
	}
	return session, user, nil
}

// UserFromRequest resolves the session cookie to a user, or nil.
func (a *Auth) UserFromRequest(r *http.Request) *store.User {
	c, err := r.Cookie(SessionCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	user, err := a.store.SessionUser(r.Context(), HashToken(c.Value))
	if err != nil {
		return nil
	}
	return user
}

// Logout invalidates the session behind the request's cookie.
func (a *Auth) Logout(r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil && c.Value != "" {
		_ = a.store.DeleteSession(r.Context(), HashToken(c.Value))
	}
}

// cookieDomain returns the Domain attribute for the session cookie: the
// base domain when the control plane is served under it (so forward-auth
// sees the cookie on instance subdomains too), and empty — a host-only
// cookie — otherwise (local dev on localhost/127.0.0.1, or a dashboard
// hosted on an unrelated domain, where a mismatched Domain would make the
// browser silently drop the cookie and break login).
func (a *Auth) cookieDomain() string {
	u, err := url.Parse(a.cfg.ControlPlaneURL)
	if err != nil {
		return ""
	}
	host := u.Hostname()
	if host == a.cfg.BaseDomain || strings.HasSuffix(host, "."+a.cfg.BaseDomain) {
		return a.cfg.BaseDomain
	}
	return ""
}

// SetSessionCookie writes the session cookie, scoped to the parent of both
// the control plane and instance subdomains whenever possible.
func (a *Auth) SetSessionCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		Domain:   a.cookieDomain(),
		Expires:  time.Now().Add(sessionTTL),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *Auth) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: "", Path: "/", Domain: a.cookieDomain(),
		MaxAge: -1, HttpOnly: true,
	})
}
