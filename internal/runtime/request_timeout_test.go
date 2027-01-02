package runtime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	adapter "github.com/1111mp/nestix/internal/adapter/gin"
	"github.com/1111mp/nestix/route"
	"go.uber.org/fx"
)

func TestRequestTimeoutCloseDoesNotWaitForBusiness(t *testing.T) {
	g := requestGraph{nodes: []Node{{Request: true, New: func() *struct{} { return &struct{}{} }}}}
	ref := scopedRef{0}
	release, checked, cleaned := make(chan struct{}), make(chan struct{}), make(chan struct{})
	stopped := make(chan struct{})
	var saved context.Context
	var instance any
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	r := route.Of("/work", func(ctx context.Context, _ struct{}) (string, error) {
		saved = ctx
		var err error
		instance, err = ref.resolve(ctx)
		if err != nil {
			t.Error(err)
		}
		<-ctx.Done()
		close(checked)
		<-release
		select {
		case <-stopped:
		default:
			t.Error("resource should already be stopped")
		}
		return "late", nil
	})
	r.BeginScope = func(ctx context.Context) (context.Context, func()) {
		scoped, finish := g.begin(ctx)
		return scoped, func() { finish(); close(cleaned) }
	}
	h, err := adapter.BuildWithMapper("", []route.Route{r}, nil, adapter.Middleware{RequestTimeout: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	s := New("", h, fx.Invoke(func(lc fx.Lifecycle) {
		lc.Append(fx.StopHook(func() { close(stopped) }))
	}))
	if err := s.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/work", nil))
	if w.Code != 408 {
		t.Fatal(w.Code, w.Body.String())
	}
	select {
	case <-checked:
	case <-time.After(3 * time.Second):
		t.Fatal("business did not observe deadline")
	}
	closeCtx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := s.Close(closeCtx); err != nil {
		t.Fatal("Close waited for timed-out business", err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("resources were not stopped")
	}
	// The worker is still blocked; Scope cleanup belongs to the worker, not Close.
	select {
	case <-cleaned:
		t.Fatal("Close released the active scope")
	default:
	}
	got, err := ref.resolve(saved)
	if err != nil || got != instance || saved.Err() != context.DeadlineExceeded {
		t.Fatal("Close changed active scope or deadline", got, err, saved.Err())
	}
	unblock()
	select {
	case <-cleaned:
	case <-time.After(3 * time.Second):
		t.Fatal("scope was not released after business exit")
	}
	if _, err := ref.resolve(saved); err == nil {
		t.Fatal("scope retained after business exit")
	}
	if w.Code != 408 || w.Body.String() != `{"code":"REQUEST_TIMEOUT"}` {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestTimeoutResponseEncodingKeepsScope(t *testing.T) {
	g := requestGraph{nodes: []Node{{Request: true, New: func() *struct{} { return &struct{}{} }}}}
	ref := scopedRef{0}
	var saved context.Context
	r := route.Of("/work", func(ctx context.Context, _ struct{}) (any, error) {
		saved = ctx
		return contractOutput{check: func() error {
			if _, err := ref.resolve(ctx); err != nil {
				t.Error("encoding lost scope", err)
			}
			return errors.New("encoding failed")
		}}, nil
	})
	r.BeginScope = g.begin
	r.Filters = []route.ExceptionFilter{route.Catch[*route.ResponseEncodingError](func(ctx context.Context, _ *route.ResponseEncodingError) *route.Error {
		if _, err := ref.resolve(ctx); err != nil {
			t.Error("encoding Filter lost scope", err)
		}
		return &route.Error{Status: 409, Code: "ENCODING"}
	})}
	h, err := adapter.BuildWithMapper("", []route.Route{r}, nil, adapter.Middleware{RequestTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/work", nil))
	if w.Code != 409 || w.Body.String() != `{"code":"ENCODING"}` {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := ref.resolve(saved); err == nil {
		t.Fatal("scope retained after response")
	}
}
