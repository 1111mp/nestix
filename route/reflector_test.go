package route_test

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/1111mp/nestix/route"
)

type orders struct{}

func (*orders) List() {}
func (orders) Empty() {}

func TestInvalidMethod(t *testing.T) {
	controller := route.Controller[orders]()
	roles := route.ListKey[string]("roles")
	for _, name := range []string{"Lits", "list", ""} {
		if _, err := route.NewReflector(roles.On(controller.Handler(name), []string{"admin"})); err == nil || name != "" && !strings.Contains(err.Error(), name) {
			t.Fatalf("method %q: %v", name, err)
		}
	}
}

func TestReflection(t *testing.T) {
	controller := route.Controller[orders]()
	handler := controller.Handler("List")
	missing := controller.Handler("Missing")
	empty := controller.Handler("Empty")
	roles := route.ListKey[string]("roles")
	public := route.ScalarKey[bool]("public")
	options := route.ObjectKey[string]("options")
	defaults := []string{"admin"}
	settings := map[string]string{"audit": "on", "label": "base"}
	reflector, err := route.NewReflector(
		roles.On(controller, defaults), roles.On(handler, []string{"staff", "admin"}), roles.On(empty, []string{}),
		public.On(controller, true), public.On(handler, false),
		options.On(controller, settings), options.On(handler, map[string]string{"label": "method"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	defaults[0], settings["label"] = "changed", "changed"
	if value, ok := public.GetAllAndOverride(reflector, missing, handler, controller); !ok || value {
		t.Fatal("explicit false must override true")
	}
	if value, ok := public.GetAllAndOverride(reflector, controller, handler); !ok || !value {
		t.Fatal("caller controls precedence")
	}
	if value, ok := roles.GetAllAndOverride(reflector, empty, controller); !ok || value == nil || len(value) != 0 {
		t.Fatal("explicit empty list must override defaults")
	}
	if _, ok := roles.GetAllAndOverride(reflector, missing); ok {
		t.Fatal("absent override")
	}
	if value, ok := roles.GetAllAndMerge(reflector, missing); ok || value != nil {
		t.Fatal("absent merge")
	}
	if value, ok := roles.GetAllAndMerge(reflector, empty); !ok || value == nil || len(value) != 0 {
		t.Fatal("empty merge must be defined")
	}
	if value, ok := public.GetAllAndMerge(reflector, handler); !ok || !slices.Equal(value, []bool{false}) {
		t.Fatal("false merge must be defined")
	}
	if _, ok := route.ListKey[string]("roles").Get(reflector, controller); ok {
		t.Fatal("independent key with identical label matched")
	}
	if _, err := route.NewReflector(public.On(handler, true), public.On(handler, false)); err == nil {
		t.Fatal("duplicate declaration accepted")
	}
	if _, err := route.NewReflector(route.Metadata{}); err == nil {
		t.Fatal("invalid declaration accepted")
	}
	other, err := route.NewReflector(public.On(handler, true))
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := public.Get(other, handler); !ok || !value {
		t.Fatal("independent reflector")
	}
	for range 2 {
		all := roles.GetAll(reflector, missing, controller, empty)
		if len(all) != 3 || all[0].Defined || !all[1].Defined || !slices.Equal(all[1].Value, []string{"admin"}) || !all[2].Defined {
			t.Fatalf("positional results: %+v", all)
		}
		all[1].Value[0] = "changed"
		list, ok := roles.GetAllAndMerge(reflector, handler, missing, controller)
		if !ok || !slices.Equal(list, []string{"staff", "admin", "admin"}) {
			t.Fatalf("list merge: %v", list)
		}
		list[0] = "changed"
		flags, ok := public.GetAllAndMerge(reflector, handler, missing, controller)
		if !ok || !slices.Equal(flags, []bool{false, true}) {
			t.Fatalf("scalar merge: %v", flags)
		}
		config, ok := options.GetAllAndMerge(reflector, controller, handler)
		if !ok || !maps.Equal(config, map[string]string{"label": "method", "audit": "on"}) {
			t.Fatalf("object merge: %v", config)
		}
		config["audit"] = "changed"
		reverse, ok := options.GetAllAndMerge(reflector, handler, controller)
		if !ok || reverse["label"] != "base" {
			t.Fatal("object precedence or isolation")
		}
		original, ok := options.Get(reflector, controller)
		if !ok || original["audit"] != "on" {
			t.Fatal("object changed")
		}
		delete(original, "audit")
	}
}

func TestExecutionContext(t *testing.T) {
	parent, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if _, ok := route.ExecutionFrom(parent); ok {
		t.Fatal("unexpected endpoint outside request")
	}
	request := httptest.NewRequestWithContext(parent, "POST", "/orders/1", strings.NewReader("payload"))
	request.Header.Set("X-Test", "original")
	endpoint := route.Route{}.WithHandler(&orders{}, "List")
	ctx := endpoint.RequestContext(request, "/orders/:id")
	type marker struct{}
	child := context.WithValue(ctx, marker{}, "child")
	execution, ok := route.ExecutionFrom(child)
	if !ok || execution.Controller() != route.Controller[orders]() || execution.Handler() != route.Controller[*orders]().Handler("List") {
		t.Fatal("target mismatch")
	}
	request.Header.Set("X-Test", "later")
	request.URL.Path = "/later"
	view := execution.Request()
	if !execution.HasHandler() || view.Header.Get("X-Test") != "original" || view.URL.Path != "/orders/1" {
		t.Fatal("snapshot changed after capture")
	}
	view.Header.Set("X-Test", "changed")
	view.URL.Path = "/changed"
	if view.Body != http.NoBody || view.GetBody != nil || execution.Request().Header.Get("X-Test") != "original" || execution.Request().URL.Path != "/orders/1" || request.URL.Path != "/later" {
		t.Fatal("request view leaks mutable request data")
	}
	want, _ := parent.Deadline()
	if got, ok := view.Context().Deadline(); !ok || !got.Equal(want) || view.Context().Value(marker{}) != "child" {
		t.Fatal("lost deadline or child value")
	}
	cancel()
	if view.Context().Err() != context.Canceled || child.Err() != context.Canceled {
		t.Fatal("lost cancellation")
	}
}

func TestExecutionRequestCopies(t *testing.T) {
	for _, h := range []http.Header{nil, {}, {"X-Nil": nil, "X-Empty": {}, "X-Multi": {"first", "second"}, "X-Other": {"a"}}} {
		req := &http.Request{Header: h}
		if len(h) > 0 {
			req.URL = &url.URL{User: url.UserPassword("original", "example"), Path: "/orders", RawQuery: "a=b"}
		}
		want := req.Clone(t.Context())
		ctx := route.Route{}.RequestContext(req, "/orders")
		ex, _ := route.ExecutionFrom(ctx)
		if req.URL != nil {
			*req.URL.User = *url.User("later")
			h["X-Multi"][0] = "later"
		}
		check := func() *http.Request {
			t.Helper()
			r := ex.Request()
			if !reflect.DeepEqual(r.Header, want.Header) || !reflect.DeepEqual(r.URL, want.URL) {
				t.Fatal("snapshot differs from independent clone")
			}
			return r
		}
		r := check()
		if r.URL != nil {
			*r.URL.User = *url.User("changed")
			r.Header["X-Multi"][1] = "changed"
			if req.URL.User.Username() != "later" || h["X-Multi"][1] != "second" {
				t.Fatal("mutation leaked into source")
			}
			for _, v := range r.Header {
				if cap(v) != len(v) {
					t.Fatal("header append could overwrite another field")
				}
			}
		}
		check()
	}
}
