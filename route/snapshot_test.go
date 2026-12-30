package route_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/1111mp/nestix/route"
)

func TestSnapshotVariants(t *testing.T) {
	for _, u := range []*url.URL{
		nil, {}, {Path: "/x", RawQuery: "a=1&a=2"}, {Path: "/x", ForceQuery: true},
		{Path: "/x/y", RawPath: "/x%2Fy"}, {Scheme: "https", Host: "example.org", User: url.User("user"), Fragment: "end"},
	} {
		for _, h := range []http.Header{
			nil, {}, {"X": nil}, {"X": {}}, {"X": {"a", "b"}}, {"X": {""}},
			{"X": {"1", "2"}, "Y": {"3"}}, {"X": {"1", "2"}, "Y": {"3", "4"}},
			{"X": {"1", "2", "3", "4"}}, {"X": {"1", "2", "3", "4"}, "Y": {"5"}},
			{"X": {"1", "2"}, "Y": {}}, {"X": {"1", "2"}, "Y": nil},
			{"X": {"1"}, "Y": {"2"}}, {"X": {"1"}, "Y": nil}, {"X": {"1"}, "Y": {"2"}, "Z": {"3"}},
		} {
			req := httptest.NewRequest("PATCH", "/x", nil)
			req.URL, req.Header = u, h
			ctx := route.Route{}.RequestContext(req, "/:id")
			ex, ok := route.ExecutionFrom(ctx)
			if !ok {
				t.Fatal("missing snapshot")
			}
			got := ex.Request()
			if got.Context() != ctx || got.Pattern != "/:id" || got.Method != req.Method || got.Host != req.Host || got.RequestURI != req.RequestURI || got.RemoteAddr != req.RemoteAddr || got.Proto != req.Proto || got.ProtoMajor != req.ProtoMajor || got.ProtoMinor != req.ProtoMinor || got.Body != http.NoBody || !reflect.DeepEqual(got.URL, u) || !reflect.DeepEqual(got.Header, h) {
				t.Fatalf("bad view of %#v %#v: %+v", u, h, got)
			}
			for k, v := range got.Header {
				if len(v) != cap(v) {
					t.Fatal("unbounded header slice")
				}
				got.Header[k] = append(v, "new")
			}
			if !reflect.DeepEqual(ex.Request().Header, h) {
				t.Fatal("append changed snapshot")
			}
		}
	}
}

func TestSnapshotAfterHandler(t *testing.T) {
	for _, accept := range [][]string{{"json"}, {"json", "xml"}} {
		t.Run(strings.Join(accept, "-"), func(t *testing.T) {
			testSnapshotAfterHandler(t, accept)
		})
	}
}

func testSnapshotAfterHandler(t *testing.T, accept []string) {
	type key struct{}
	parent, cancel := context.WithCancelCause(context.WithValue(t.Context(), key{}, "parent"))
	defer cancel(nil)
	req := httptest.NewRequestWithContext(parent, "GET", "/orders?x=1", nil)
	req.Header.Set("Authorization", "private-token")
	for _, value := range accept {
		req.Header.Add("Accept", value)
	}
	ctx := route.Route{}.RequestContext(req, "/orders")
	if strings.Contains(fmt.Sprintf("%v %#v", ctx, ctx), "private-token") {
		t.Fatal("context exposed headers")
	}
	child, cancelChild := context.WithCancel(ctx)
	defer cancelChild()
	ex, ok := route.ExecutionFrom(child)
	if !ok || child.Value(key{}) != "parent" {
		t.Fatal("parent value lost")
	}
	cause := errors.New("finished")
	cancel(cause)
	req.Header["Authorization"][0] = "later"
	req.Header["Accept"][len(accept)-1] = "later"
	*req.URL = url.URL{}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			r := ex.Request()
			if r.Context() != child || context.Cause(r.Context()) != cause || r.URL.Path != "/orders" || r.URL.RawQuery != "x=1" || r.Header.Get("Authorization") != "private-token" || !reflect.DeepEqual(r.Header.Values("Accept"), accept) {
				t.Error("lost captured state")
				return
			}
			r.URL.Path = "/changed"
			r.Header["Authorization"][0] = "changed"
			r.Header["Accept"][len(accept)-1] = "changed"
			r.Header.Add("Accept", "new")
		})
	}
	wg.Wait()
	detached := context.WithoutCancel(ctx)
	view, ok := route.ExecutionFrom(detached)
	if !ok || view.Request().Context().Err() != nil || context.Cause(detached) != nil {
		t.Fatal("lost WithoutCancel semantics")
	}
}

func TestSnapshotProtocolAndEndpointCopies(t *testing.T) {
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
