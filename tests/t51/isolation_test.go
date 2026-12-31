package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	adapter "github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/internal/runtime"
	"github.com/1111mp/nestix/route"
	"go.uber.org/fx"
)

var errStart = errors.New("injected HTTP start failure")

type instance struct {
	cfg    *Config
	repo   *Repo
	server *httptest.Server
	app    *fx.App
	events []string
	mu     sync.Mutex
	seen   []*Controller
}

func (a *instance) observe(c *Controller) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.seen = append(a.seen, c)
}

// The first two slots in this fixture are Config and Repo. Only New changes,
// so the cloned nodes can retain the read-only input slices.
func start(ctx context.Context, graph []runtime.Node, mode, name string, fail bool) (*instance, error) {
	a := &instance{cfg: &Config{Name: name}, repo: &Repo{Name: "mock-" + name}}
	a.repo.Observe = a.observe
	var overrides []fx.Option
	switch mode {
	case "instance":
		graph = slices.Clone(graph)
		graph[0].New = func() *Config { return a.cfg }
		graph[1].New = func(c *Config) (*Repo, error) {
			if c != a.cfg {
				return nil, errors.New("wrong config")
			}
			return a.repo, nil
		}
	case "fx", "concrete-only":
		overrides = append(overrides, fx.Replace(
			fx.Annotate(a.cfg, fx.ResultTags(`name:"nestix0"`)),
			fx.Annotate(a.repo, fx.ResultTags(`name:"nestix1"`)),
		))
		if mode == "fx" {
			overrides = append(overrides, fx.Replace(fx.Annotate(a.repo, fx.As(new(Store)), fx.ResultTags(`name:"nestix1"`))))
		}
	default:
		panic(mode)
	}
	var routes []route.Route
	opts, err := runtime.Assembly(graph, &routes, nil, nil, nil, nil)
	if err != nil {
		return a, err
	}
	a.app = fx.New(fx.NopLogger, opts, fx.Options(overrides...), fx.Invoke(fx.Annotate(
		func(lc fx.Lifecycle, cfg *Config, repo *Repo) error {
			if cfg != a.cfg || repo != a.repo {
				return errors.New("singleton override missed")
			}
			h, err := adapter.Build("", routes)
			if err != nil {
				return err
			}
			for _, resource := range []string{"config", "repo", "http"} {
				lc.Append(fx.Hook{
					OnStart: func(context.Context) error {
						a.events = append(a.events, "+"+resource)
						switch resource {
						case "repo":
							repo.Open.Store(true)
						case "http":
							if fail {
								return errStart
							}
							a.server = httptest.NewServer(h)
						}
						return nil
					},
					OnStop: func(context.Context) error {
						a.events = append(a.events, "-"+resource)
						switch resource {
						case "http":
							a.server.Close()
						case "repo":
							repo.Open.Store(false)
						}
						return nil
					},
				})
			}
			return nil
		}, fx.ParamTags("", `name:"nestix0"`, `name:"nestix1"`))))
	return a, a.app.Start(ctx)
}

func (a *instance) check(ctx context.Context, user, store string) error {
	req, err := http.NewRequestWithContext(ctx, "GET", a.server.URL+"/di/check", nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-User", user)
	resp, err := a.server.Client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var got Result
	err = json.NewDecoder(resp.Body).Decode(&got)
	want := Result{a.cfg.Name, a.repo.Name, store, user, true, true, true}
	if err != nil || resp.StatusCode != 200 || got != want {
		return fmt.Errorf("HTTP %d got %+v want %+v decode %v", resp.StatusCode, got, want, err)
	}
	return nil
}

func (a *instance) stop(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.app.Stop(ctx); err != nil {
		t.Error(err)
	}
	a.verifyClosed(t, []string{"+config", "+repo", "+http", "-http", "-repo", "-config"})
}

func (a *instance) verifyClosed(t *testing.T, want []string) {
	t.Helper()
	if !slices.Equal(a.events, want) || a.repo.Open.Load() {
		t.Errorf("%s events %v, open %v", a.cfg.Name, a.events, a.repo.Open.Load())
	}
}

func TestIsolation(t *testing.T) {
	for _, mode := range []string{"fx", "instance"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			graph := isolationGraph()
			var apps [2]*instance
			var errs [2]error
			var wg sync.WaitGroup
			for i, name := range []string{"A", "B"} {
				wg.Go(func() { apps[i], errs[i] = start(ctx, graph, mode, name, false) })
			}
			wg.Wait()
			for i, err := range errs {
				if err != nil {
					t.Error(err)
				} else {
					t.Cleanup(func() {
						if apps[i].repo.Open.Load() {
							apps[i].stop(t)
						}
					})
				}
			}
			if t.Failed() {
				return
			}
			a, b := apps[0], apps[1]
			const requests = 16
			for _, app := range apps {
				for i := range requests {
					wg.Go(func() {
						if err := app.check(ctx, fmt.Sprintf("%s-%d", app.cfg.Name, i), app.repo.Name); err != nil {
							t.Error(err)
						}
					})
				}
			}
			wg.Wait()
			a.stop(t)
			failed, err := start(ctx, graph, mode, "C", true)
			if !errors.Is(err, errStart) {
				t.Fatalf("rollback: %v", err)
			}
			failed.verifyClosed(t, []string{"+config", "+repo", "+http", "-repo", "-config"})
			if err := b.check(ctx, "survivor", b.repo.Name); err != nil {
				t.Fatal(err)
			}
			b.stop(t)
			identities := map[*Identity]bool{}
			tokens := map[*Token]bool{}
			for i, app := range apps {
				if len(app.seen) != requests+i {
					t.Fatalf("observed %d controllers", len(app.seen))
				}
				for _, c := range app.seen {
					if c.Config != app.cfg || c.Repo != app.repo || c.Service.Store != app.repo || c.Service != app.seen[0].Service {
						t.Fatal("singleton identity changed")
					}
					if identities[c.Left.ID] || c.Left.ID != c.Right.ID {
						t.Fatal("request identity mismatch")
					}
					identities[c.Left.ID] = true
					for _, token := range []*Token{c.Left.Token, c.Right.Token} {
						if token == nil || tokens[token] {
							t.Fatal("transient token reused")
						}
						tokens[token] = true
					}
				}
			}
			if graph[0].New.(func() *Config)().Name != "base" || graph[1].New.(func(*Config) *Repo)(a.cfg).Name != "original-A" {
				t.Fatal("shared graph modified")
			}
		})
	}
}

func TestConcreteOnly(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	a, err := start(ctx, isolationGraph(), "concrete-only", "A", false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.stop(t)
	// The named Store view still invokes the original constructor.
	if err := a.check(ctx, "counterexample", "original-A"); err != nil {
		t.Fatal(err)
	}
}

func TestRequestConstructorReplacement(t *testing.T) {
	type factory func() *Token
	graph := isolationGraph()
	graph[4].New = func() (*Token, error) { return &Token{N: 41}, nil }
	graph[6].New = factory(func() *Token { return &Token{N: 42} })
	a, err := start(t.Context(), graph, "instance", "A", false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.stop(t)
	if err := a.check(t.Context(), "user", a.repo.Name); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.seen) != 1 || a.seen[0].Left.Token.N != 41 || a.seen[0].Right.Token.N != 42 {
		t.Fatal("request constructor replacement missed")
	}
	if graph[4].Direct == nil || graph[6].Direct == nil {
		t.Fatal("modified caller's graph")
	}
}
