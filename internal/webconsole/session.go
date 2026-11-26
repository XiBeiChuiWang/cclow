package webconsole

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"time"
)

const absoluteLifetime = 8 * time.Hour
const idleLifetime = 30 * time.Minute

type session struct {
	csrf          string
	created, last time.Time
	ctx           context.Context
	cancel        context.CancelFunc
}
type loginFailures struct {
	count int
	since time.Time
}

func token() string {
	raw := make([]byte, 32)
	if _, e := rand.Read(raw); e != nil {
		panic("secure randomness unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}
func (c *console) cookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: c.cookieName, Value: value, Path: "/", HttpOnly: true, Secure: c.origin.Scheme == "https", SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
func (c *console) originAllowed(r *http.Request) bool {
	return r.Header.Get("Origin") == c.options.Origin
}
func (c *console) readSession(r *http.Request, touch bool) (*session, bool) {
	cookie, e := r.Cookie(c.cookieName)
	if e != nil || len(cookie.Value) != 43 {
		return nil, false
	}
	key := sha256.Sum256([]byte(cookie.Value))
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.sessions[key]
	if s == nil {
		return nil, false
	}
	at := c.now()
	if !at.Before(s.created.Add(absoluteLifetime)) || !at.Before(s.last.Add(idleLifetime)) {
		delete(c.sessions, key)
		s.cancel()
		return nil, false
	}
	if touch {
		s.last = at
	}
	return s, true
}
func (c *console) sessionView(s *session) map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return map[string]any{"authenticated": true, "subject_type": "admin", "csrf_token": s.csrf, "expires_at": s.created.Add(absoluteLifetime), "idle_expires_at": s.last.Add(idleLifetime)}
}
func (c *console) writeAuthorized(r *http.Request, s *session) bool {
	return c.originAllowed(r) && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(s.csrf)) == 1
}
func (c *console) forget(r *http.Request) {
	cookie, e := r.Cookie(c.cookieName)
	if e != nil {
		return
	}
	key := sha256.Sum256([]byte(cookie.Value))
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.sessions[key]; s != nil {
		delete(c.sessions, key)
		s.cancel()
	}
}
func (c *console) sessionEndpoint(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		c.login(w, r)
		return
	}
	s, ok := c.readSession(r, true)
	if !ok {
		problem(w, 401, "SESSION_REQUIRED", "administrator login required")
		return
	}
	switch r.Method {
	case "GET":
		writeJSON(w, 200, c.sessionView(s))
	case "DELETE":
		if !c.writeAuthorized(r, s) {
			problem(w, 403, "CSRF_REJECTED", "same-origin request and CSRF token required")
			return
		}
		c.forget(r)
		c.cookie(w, "", -1)
		w.WriteHeader(204)
	default:
		problem(w, 405, "METHOD_NOT_ALLOWED", "method not allowed")
	}
}
func (c *console) login(w http.ResponseWriter, r *http.Request) {
	if !c.originAllowed(r) {
		problem(w, 403, "ORIGIN_REJECTED", "configured Console Origin required")
		return
	}
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		problem(w, 415, "UNSUPPORTED_MEDIA_TYPE", "application/json required")
		return
	}
	ip, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil {
		ip = r.RemoteAddr
	}
	c.mu.Lock()
	at := c.now()
	failure := c.failures[ip]
	blocked := failure.count >= 5 && at.Sub(failure.since) < time.Minute
	c.mu.Unlock()
	if blocked {
		w.Header().Set("Retry-After", "60")
		problem(w, 429, "LOGIN_RATE_LIMIT", "retry after one minute")
		return
	}
	var in struct {
		Key string `json:"admin_key"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&in) != nil || decoder.Decode(new(any)) != io.EOF {
		problem(w, 400, "INVALID_BODY", "exactly one JSON object with admin_key required")
		return
	}
	supplied := sha256.Sum256([]byte(in.Key))
	in.Key = ""
	if subtle.ConstantTimeCompare(supplied[:], c.keyHash[:]) != 1 {
		c.mu.Lock()
		if at.Sub(failure.since) >= time.Minute {
			failure = loginFailures{since: at}
		}
		failure.count++
		if len(c.failures) >= 1024 {
			for key, v := range c.failures {
				if at.Sub(v.since) >= time.Minute {
					delete(c.failures, key)
				}
			}
		}
		if len(c.failures) < 1024 {
			c.failures[ip] = failure
		}
		c.mu.Unlock()
		problem(w, 401, "INVALID_ADMIN_KEY", "administrator credential is invalid")
		return
	}
	c.forget(r)
	id, csrf := token(), token()
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{csrf: csrf, created: at, last: at, ctx: ctx, cancel: cancel}
	c.mu.Lock()
	delete(c.failures, ip)
	for key, old := range c.sessions {
		if !at.Before(old.created.Add(absoluteLifetime)) || !at.Before(old.last.Add(idleLifetime)) {
			delete(c.sessions, key)
			old.cancel()
		}
	}
	if len(c.sessions) >= 1024 {
		c.mu.Unlock()
		cancel()
		problem(w, 503, "SESSION_CAPACITY", "too many active administrator sessions")
		return
	}
	c.sessions[sha256.Sum256([]byte(id))] = s
	c.mu.Unlock()
	c.cookie(w, id, int(absoluteLifetime.Seconds()))
	writeJSON(w, 201, c.sessionView(s))
}

// Closing the subscription HTTP request does not issue a Core Run cancellation.
func (c *console) subscriptionContext(r *http.Request, s *session) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(r.Context())
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.ctx.Done():
				cancel()
				return
			case <-ticker.C:
				if _, ok := c.readSession(r, false); !ok {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, cancel
}
