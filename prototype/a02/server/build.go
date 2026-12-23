// Package server adapts generated route tables to Gin without opening a socket.
package server

import (
	"fmt"
	"net/http"

	"github.com/1111mp/gin-app/prototype/a02/route"
	"github.com/gin-gonic/gin"
)

type Module interface{ Spec() []route.Route }

type Native struct {
	Method, Path, Source string
	Handler              gin.HandlerFunc
}

type App struct{ engine *gin.Engine }

func (a *App) Handler() http.Handler { return a.engine }

func Build(native []Native, modules ...Module) (*App, error) {
	engine := gin.New()
	engine.Use(requestBoundary)
	entries := append([]Native(nil), native...)
	for _, m := range modules {
		for _, r := range m.Spec() {
			h, err := adapt(r)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", r.Source, r.Handler, err)
			}
			entries = append(entries, Native{r.Method, r.Path, r.Source + " " + r.Handler, h})
		}
	}
	for i, entry := range entries {
		if entry.Handler == nil || entry.Source == "" || entry.Path == "" || entry.Path[0] != '/' {
			return nil, fmt.Errorf("invalid route %s %s at %q", entry.Method, entry.Path, entry.Source)
		}
		if !register(engine, entry) {
			// Gin may have partially mutated its tree. Replay only on failure to
			// identify the other declaration without parsing Gin's panic text.
			if register(gin.New(), entry) {
				for _, prior := range entries[:i] {
					if prior.Method != entry.Method {
						continue
					}
					pair := gin.New()
					if register(pair, prior) && !register(pair, entry) {
						return nil, fmt.Errorf("%s %s at %s conflicts with %s %s at %s", entry.Method, entry.Path, entry.Source, prior.Method, prior.Path, prior.Source)
					}
				}
			}
			return nil, fmt.Errorf("cannot register %s %s at %s", entry.Method, entry.Path, entry.Source)
		}
	}
	return &App{engine}, nil
}

// Restrict recovery to the Gin registration call.
func register(engine *gin.Engine, entry Native) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	engine.Handle(entry.Method, entry.Path, entry.Handler)
	return true
}
