// Package auth demonstrates server-side sessions. Only the Guard contract
// crosses the Nestix module boundary, not the store.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"sync"
	"time"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/appconfig"
	"github.com/1111mp/nestix/route"
)

type CookieSessionGuard interface{ route.Guard }

var Module = nestix.Module{
	Providers:   []any{NewSessions},
	Controllers: []any{Login{}},
	Exports:     []any{nestix.Export[CookieSessionGuard]()},
}

type identityKey struct{}
type Identity struct {
	Name          string
	Tenant, Admin bool
	CSRF          string
}

func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, id)
}
func Current(ctx context.Context) Identity {
	id, _ := ctx.Value(identityKey{}).(Identity)
	return id
}

type settings struct {
	Password string `env:"SHOP_DEMO_PASSWORD" default:"demo-only" validate:"required"`
}
type session struct {
	id      Identity
	expires time.Time
}
type Sessions struct {
	mu       sync.RWMutex
	password string
	// One active session for each of the two demo accounts.
	active map[string]session
}

func NewSessions(lookup appconfig.Lookup) (*Sessions, error) {
	cfg, err := appconfig.Load[settings](lookup)
	if err != nil {
		return nil, err
	}
	return &Sessions{password: cfg.Password, active: make(map[string]session)}, nil
}

// @Controller /sessions
type Login struct {
	Store *Sessions `inject:""`
}
type credentials struct {
	User     string `json:"user" binding:"required"`
	Password string `json:"password" binding:"required"`
}
type ticket struct {
	Session string `json:"session"`
	CSRF    string `json:"csrf"`
}

// @POST /login
func (l *Login) Create(_ context.Context, in credentials) (ticket, error) {
	s := l.Store
	if (in.User != "alice" && in.User != "reader") || subtle.ConstantTimeCompare([]byte(in.Password), []byte(s.password)) != 1 {
		return ticket{}, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
	}
	t := ticket{rand.Text(), rand.Text()}
	id := Identity{Name: in.User, Tenant: true, Admin: in.User == "alice", CSRF: t.CSRF}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.active {
		if v.id.Name == in.User {
			delete(s.active, k)
		}
	}
	s.active[t.Session] = session{id, time.Now().Add(15 * time.Minute)}
	return t, nil
}
func (s *Sessions) CanActivate(ctx context.Context, h http.Header) (context.Context, error) {
	cookies := (&http.Request{Header: h}).CookiesNamed("session")
	if len(cookies) == 1 {
		s.mu.RLock()
		v, ok := s.active[cookies[0].Value]
		s.mu.RUnlock()
		if ok && time.Now().Before(v.expires) {
			return WithIdentity(ctx, v.id), nil
		}
	}
	return nil, &route.Error{Status: 401, Code: "UNAUTHORIZED"}
}
