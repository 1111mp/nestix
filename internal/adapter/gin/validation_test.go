package gin

import (
	"context"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
)

type validatedInput struct {
	Name  string `json:"name" binding:"required"`
	calls int
}

func (in *validatedInput) Validate() error {
	if in.Name == "" {
		panic("Validate ran before tag validation")
	}
	in.calls++
	if in.Name == "reject" {
		return &route.Error{Status: 422, Code: "CUSTOM"}
	}
	return nil
}
func TestInputValidationOrder(t *testing.T) {
	r := route.Of("POST /", func(_ context.Context, in validatedInput) (string, error) {
		if in.calls != 1 {
			t.Fatalf("Validate calls %d", in.calls)
		}
		return in.Name, nil
	})
	r.Pipes = []route.PipeTransform{trimValidated{}}
	h, err := Build("", []route.Route{r})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body   string
		status int
		out    string
	}{
		{`{"name":" Ada "}`, 200, `"Ada"`},
		{`{"name":"  "}`, 400, `{"code":"INVALID_ARGUMENT"}`},
		{`{"name":"reject"}`, 422, `{"code":"CUSTOM"}`},
	} {
		req := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.status || w.Body.String() != tc.out {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
}

type trimValidated struct{}

func (trimValidated) Transform(_ context.Context, in any, _ route.ArgumentMetadata) error {
	in.(*validatedInput).Name = strings.TrimSpace(in.(*validatedInput).Name)
	return nil
}
func TestValidationPlan(t *testing.T) {
	type child struct {
		N int `binding:"gt=0"`
	}
	type recursive struct{ Next *recursive }
	for _, tc := range []struct {
		in   any
		want bool
	}{
		{struct{}{}, false}, {comparisonInput{}, false}, {recursive{}, false},
		{struct{ Child child }{}, true}, {struct {
			Children []child `binding:"dive"`
		}{}, true},
		{struct {
			Child child `binding:"-"`
		}{}, false},
	} {
		var plan fieldPlan
		plan.prepare(reflect.TypeOf(tc.in))
		if plan.hasValidation != tc.want {
			t.Fatalf("%T: %v", tc.in, plan.hasValidation)
		}
	}
	v := new(inputValidator)
	if err := v.validate(&struct{ Child child }{}, true); err == nil {
		t.Fatal("nested tag was skipped")
	}
	v = new(inputValidator)
	if err := v.validate(&comparisonInput{}, false); err != nil || v.engine != nil {
		t.Fatal("unused validator initialized")
	}
}

type customOnly struct{ Called bool }

func (in *customOnly) Validate() error { in.Called = true; return nil }
func TestCustomOnlyValidation(t *testing.T) {
	v := new(inputValidator)
	in := new(customOnly)
	if err := v.validate(in, false); err != nil || !in.Called || v.engine != nil {
		t.Fatal("custom validation failed")
	}
}
