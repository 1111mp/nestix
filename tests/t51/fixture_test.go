package main

import (
	"context"
	"sync/atomic"

	"github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
)

type Config struct{ Name string }
type Store interface{ Owner() string }
type Repo struct {
	Name    string
	Open    atomic.Bool
	Observe func(*Controller)
}

func (r *Repo) Owner() string { return r.Name }
func NewConfig() *Config      { return &Config{"base"} }
func NewRepo(c *Config) *Repo { return &Repo{Name: "original-" + c.Name} }

type Service struct {
	Store Store
}
type Identity struct{ User string }

func NewIdentity(ctx context.Context) *Identity {
	ex, _ := route.ExecutionFrom(ctx)
	return &Identity{ex.Request().Header.Get("X-User")}
}

type Token struct{ N int }
type Left struct {
	ID    *Identity
	Token *Token
}
type Right struct {
	ID    *Identity
	Token *Token
}

type Controller struct {
	Config  *Config
	Repo    *Repo
	Service *Service
	Left    *Left
	Right   *Right
}

type Result struct {
	Config, Repo, Store, User          string
	Open, SameIdentity, DistinctTokens bool
}

func (c *Controller) Check(context.Context, struct{}) (Result, error) {
	if c.Repo.Observe != nil {
		c.Repo.Observe(c)
	}
	return Result{
		Config: c.Config.Name, Repo: c.Repo.Name, Store: c.Service.Store.Owner(),
		User: c.Left.ID.User, Open: c.Repo.Open.Load(),
		SameIdentity:   c.Left.ID == c.Right.ID,
		DistinctTokens: c.Left.Token != c.Right.Token,
	}, nil
}

// Keep the runtime contract independent of compiler output. Token has two
// transient slots and a direct constructor for the replacement fallback test.
func isolationGraph() []nestix.NodeV1 {
	token := nestix.NodeV1{
		Label: "Token", Request: true, New: func() *Token { return &Token{} },
		DirectType: (func() *Token)(nil),
		Direct:     func(fn any, _ [4]any) any { return fn.(func() *Token)() },
	}
	return []nestix.NodeV1{
		{Label: "Config", New: NewConfig},
		{Label: "Repo", New: NewRepo, Inputs: []int{0}},
		{Label: "Service", New: func(s Store) *Service { return &Service{s} }, Inputs: []int{1}},
		{Label: "Identity", Request: true, New: NewIdentity},
		token,
		{Label: "Left", Request: true, New: func(id *Identity, t *Token) *Left { return &Left{id, t} }, Inputs: []int{3, 4}},
		token,
		{Label: "Right", Request: true, New: func(id *Identity, t *Token) *Right { return &Right{id, t} }, Inputs: []int{3, 6}},
		{Label: "Controller", Request: true, Inputs: []int{0, 1, 2, 5, 7},
			New: func(cfg *Config, repo *Repo, svc *Service, l *Left, r *Right) *Controller {
				return &Controller{cfg, repo, svc, l, r}
			},
			Routes: func(v any) []route.Route {
				return []route.Route{nestix.ScopedMethodV1("/di/check", v.(nestix.ResolveV1), (*Controller).Check).WithHandler((*Controller)(nil), "Check")}
			},
		},
	}
}
