package httpapi

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

const cookieName = "agentcore_session"

type adminSession struct {
	csrf    string
	expires time.Time
}
type sessions struct {
	mu      sync.Mutex
	user    string
	salt    []byte
	digest  []byte
	values  map[string]adminSession
	secure  bool
	permits chan struct{}
}

func newSessions(user, password string, secure bool) *sessions {
	salt := make([]byte, 16)
	if _, e := rand.Read(salt); e != nil {
		panic(e)
	}
	key, _ := pbkdf2.Key(sha256.New, password, salt, 210000, 32)
	return &sessions{user: user, salt: salt, digest: key, values: make(map[string]adminSession), secure: secure, permits: make(chan struct{}, 2)}
}
func (s *sessions) login(c *app.RequestContext) {
	var b struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !s.sameOrigin(c) {
		sendError(c, 403, "ORIGIN_DENIED", "Invalid request origin")
		return
	}
	if !decode(c, &b) {
		return
	}
	if s.user == "" || len(b.Password) > 1024 {
		sendError(c, 401, "UNAUTHORIZED", "Invalid credentials")
		return
	}
	select {
	case s.permits <- struct{}{}:
		defer func() { <-s.permits }()
	default:
		sendError(c, 429, "LOGIN_BUSY", "Try again")
		return
	}
	key, _ := pbkdf2.Key(sha256.New, b.Password, s.salt, 210000, 32)
	if subtle.ConstantTimeCompare(key, s.digest) != 1 || b.Username != s.user {
		sendError(c, 401, "UNAUTHORIZED", "Invalid credentials")
		return
	}
	now := time.Now()
	id, csrf := runtime.NewID("session"), runtime.NewID("csrf")
	s.mu.Lock()
	for k, v := range s.values {
		if v.expires.Before(now) {
			delete(s.values, k)
		}
	}
	delete(s.values, string(c.Cookie(cookieName)))
	if len(s.values) >= 128 {
		var earliest string
		var at time.Time
		for k, v := range s.values {
			if earliest == "" || v.expires.Before(at) {
				earliest = k
				at = v.expires
			}
		}
		delete(s.values, earliest)
	}
	s.values[id] = adminSession{csrf: csrf, expires: now.Add(12 * time.Hour)}
	s.mu.Unlock()
	c.SetCookie(cookieName, id, 12*3600, "/admin/v1", "", protocol.CookieSameSiteStrictMode, s.secure, true)
	c.Response.Header.Set("Cache-Control", "no-store")
	c.JSON(200, map[string]string{"csrf_token": csrf, "username": s.user})
}
func (s *sessions) get(c *app.RequestContext) (adminSession, bool) {
	id := string(c.Cookie(cookieName))
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.values[id]
	if !ok {
		return v, false
	}
	if !time.Now().Before(v.expires) {
		delete(s.values, id)
		return v, false
	}
	return v, true
}
func (s *sessions) sameOrigin(c *app.RequestContext) bool {
	origin := string(c.GetHeader("Origin"))
	if origin == "" {
		return true
	}
	u, e := url.Parse(origin)
	return e == nil && u.User == nil && (u.Scheme == "https" || u.Scheme == "http") && strings.EqualFold(u.Host, string(c.Request.Host()))
}
func (s *sessions) check(ctx context.Context, c *app.RequestContext) {
	v, ok := s.get(c)
	if !ok {
		sendError(c, 401, "ADMIN_REQUIRED", "Management login required")
		c.Abort()
		return
	}
	method := string(c.Method())
	if method != "GET" && method != "HEAD" && (subtle.ConstantTimeCompare([]byte(v.csrf), c.GetHeader("X-CSRF-Token")) != 1 || !s.sameOrigin(c)) {
		sendError(c, 403, "CSRF_DENIED", "Request verification failed")
		c.Abort()
		return
	}
	c.Response.Header.Set("Cache-Control", "no-store")
	c.Next(ctx)
}
func (a *API) principal(ctx context.Context, c *app.RequestContext) (domain.Principal, error) {
	var p domain.Principal
	h := string(c.GetHeader("Authorization"))
	if !strings.HasPrefix(h, "Bearer ") {
		return p, domain.ErrUnauthorized
	}
	token := strings.TrimPrefix(h, "Bearer ")
	if token == "" || len(token) > 256 || strings.ContainsAny(token, " \t,\r\n") {
		return p, domain.ErrUnauthorized
	}
	p, e := a.Store.Authenticate(ctx, token)
	if e != nil {
		return p, e
	}
	have := false
	var bad bool
	c.Request.Header.VisitAll(func(key, value []byte) {
		if strings.EqualFold(string(key), "X-User-ID") {
			if have {
				bad = true
			}
			have = true
			p.User = string(value)
		}
	})
	if have && (p.User == "" || len(p.User) > 160 || strings.ContainsRune(p.User, ',') || strings.IndexFunc(p.User, unicode.IsControl) >= 0 || strings.TrimSpace(p.User) != p.User) {
		bad = true
	}
	if bad {
		return domain.Principal{}, domain.ErrInvalid
	}
	return a.Users.Observe(ctx, p, "api", p.App, "")
}
