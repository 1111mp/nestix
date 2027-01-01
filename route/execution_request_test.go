package route_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
)

func TestExecutionRequestReference(t *testing.T) {
	req := httptest.NewRequest("POST", "/orders?x=1", strings.NewReader("payload"))
	req.Header.Set("Authorization", "private-token")
	ctx := route.Route{}.RequestContext(req, "/orders")
	ex, ok := route.ExecutionFrom(ctx)
	if !ok || ex.Request() != req || ex.Request() != ex.Request() {
		t.Fatal("execution must retain the original request")
	}
	if ex.Pattern() != "/orders" || req.Pattern != "/orders" {
		t.Fatal("missing route pattern")
	}
	if strings.Contains(fmt.Sprintf("%v %#v", ctx, ctx), "private-token") {
		t.Fatal("context exposed headers")
	}
	req.Header.Set("X-ID", "original")
	if ex.Request().Header.Get("X-ID") != "original" {
		t.Fatal("request changes are not visible")
	}
	ex.Request().Header.Set("X-ID", "changed")
	ex.Request().URL.Path = "/changed"
	if req.Header.Get("X-ID") != "changed" || req.URL.Path != "/changed" {
		t.Fatal("execution returned an isolated request")
	}
	body, err := io.ReadAll(ex.Request().Body)
	if err != nil || string(body) != "payload" {
		t.Fatalf("original body was lost: %q, %v", body, err)
	}
	rest, err := io.ReadAll(req.Body)
	if err != nil || len(rest) != 0 {
		t.Fatal("request body is not shared")
	}
}

func TestExecutionContextParentSemantics(t *testing.T) {
	type key struct{}
	parent, cancel := context.WithCancelCause(context.WithValue(t.Context(), key{}, "parent"))
	defer cancel(nil)
	req := httptest.NewRequestWithContext(parent, "GET", "/orders", nil)
	ctx := route.Route{}.RequestContext(req, "/orders")
	child := context.WithValue(ctx, key{}, "child")
	ex, ok := route.ExecutionFrom(child)
	if !ok || child.Value(key{}) != "child" || ex.Request() != req || ex.Request().Context() != parent {
		t.Fatal("execution must preserve both the component and original request contexts")
	}
	cause := errors.New("finished")
	cancel(cause)
	if context.Cause(child) != cause || context.Cause(ex.Request().Context()) != cause {
		t.Fatal("lost cancellation cause")
	}
	detached := context.WithoutCancel(child)
	detachedEx, ok := route.ExecutionFrom(detached)
	if !ok || detached.Err() != nil || detachedEx.Request() != req || detachedEx.Request().Context().Err() != context.Canceled {
		t.Fatal("deriving a context must not replace the original request context")
	}
}

func TestRequestProtocolAndEndpointCopies(t *testing.T) {
	policy, err := route.NewReflector()
	if err != nil {
		t.Fatal(err)
	}
	base := route.Route{}.WithReflector(policy).WithHandler(&orders{}, "List")
	edited := base
	edited.Handler = route.Controller[orders]().Handler("Empty")
	cleared := base
	cleared.Handler = route.Target{}
	for _, tc := range []struct {
		name         string
		major, minor int
	}{
		{"HTTP/1.0", 1, 0}, {"HTTP/1.1", 1, 1}, {"HTTP/2.0", 2, 0}, {"HTTP/3.0", 3, 0},
		{"HTTP/1.1", 2, 0}, {"CUSTOM", 1, 1}, {"", 0, 0},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Proto, req.ProtoMajor, req.ProtoMinor = tc.name, tc.major, tc.minor
		for _, endpoint := range []route.Route{base, edited, cleared, base.WithHandler(orders{}, "Empty"), base.WithReflector(nil), {Handler: edited.Handler}} {
			want := endpoint.Handler
			ctx := endpoint.RequestContext(req, "/")
			endpoint.Handler = route.Target{}
			ex, ok := route.ExecutionFrom(ctx)
			if !ok || ex.Handler() != want {
				t.Fatalf("handler = %v, want %v", ex.Handler(), want)
			}
			r := ex.Request()
			if r.Proto != tc.name || r.ProtoMajor != tc.major || r.ProtoMinor != tc.minor {
				t.Fatalf("protocol changed for %+v", tc)
			}
		}
	}
	for _, endpoint := range []route.Route{base, edited, cleared, base.WithHandler(orders{}, "Empty")} {
		ex, _ := route.ExecutionFrom(endpoint.RequestContext(&http.Request{}, "/"))
		if ex.Reflector() != policy {
			t.Fatal("lost reflector when changing handler")
		}
	}
	ex, _ := route.ExecutionFrom(base.WithReflector(nil).RequestContext(&http.Request{}, "/"))
	if ex.Reflector() != nil {
		t.Fatal("stale reflector")
	}
}
