//go:generate go run generate.go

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
	Store Store `inject:""`
}
type Identity struct{ User string }

func NewIdentity(ctx context.Context) *Identity {
	ex, _ := route.ExecutionFrom(ctx)
	return &Identity{ex.Request().Header.Get("X-User")}
}

type Token struct{ N int }
type Left struct {
	ID    *Identity `inject:""`
	Token *Token    `inject:""`
}
type Right struct {
	ID    *Identity `inject:""`
	Token *Token    `inject:""`
}

// @Controller /di
type Controller struct {
	Config  *Config  `inject:""`
	Repo    *Repo    `inject:""`
	Service *Service `inject:""`
	Left    *Left    `inject:""`
	Right   *Right   `inject:""`
}

type Result struct {
	Config, Repo, Store, User          string
	Open, SameIdentity, DistinctTokens bool
}

// @GET /check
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

var AppModule = nestix.Module{
	Providers: []any{
		NewConfig, NewRepo, Service{}, nestix.RequestScoped(NewIdentity),
		nestix.Transient(Token{}), Left{}, Right{},
	},
	Controllers: []any{Controller{}},
}

func main() {
	if err := nestix.New(AppModule).Listen(":8080"); err != nil {
		panic(err)
	}
}
