package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/1111mp/gin-app/prototype/a02/internal/orders"
	"github.com/1111mp/gin-app/prototype/a02/internal/users"
	"github.com/1111mp/gin-app/prototype/a02/route"
	"github.com/1111mp/gin-app/prototype/a02/server"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

const media = "application/json; charset=utf-8"

func serve(t *testing.T, native []server.Native, mods ...server.Module) *httptest.Server {
	t.Helper()
	app, err := server.Build(native, mods...)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(app.Handler())
	t.Cleanup(s.Close)
	return s
}

func request(t *testing.T, s *httptest.Server, path, ct, body string, status int, want string, fields ...string) string {
	t.Helper()
	req, err := http.NewRequest("POST", s.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", ct)
	resp, err := s.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	id := resp.Header.Get("X-Request-ID")
	if err != nil || resp.StatusCode != status || id == "" || bytes.Contains(b, []byte(secret)) {
		t.Fatalf("%s %s: %v %d %s", path, body, err, resp.StatusCode, b)
	}
	if status < 400 {
		if string(b) != want {
			t.Fatalf("want %s, got %s", want, b)
		}
	} else {
		var got struct {
			Code, Message string
			RequestID     string `json:"request_id"`
			Fields        []string
		}
		if json.Unmarshal(b, &got) != nil || got.RequestID != id || got.Code != want || got.Message == "" || !slices.Equal(got.Fields, fields) {
			t.Fatalf("%s: want %s %v, got %s", body, want, fields, b)
		}
	}
	return string(b)
}

type countValidator struct {
	binding.StructValidator
	calls atomic.Int32
}

func (v *countValidator) ValidateStruct(in any) error {
	v.calls.Add(1)
	return v.StructValidator.ValidateStruct(in)
}

func TestR10IsolatedSources(t *testing.T) {
	type edit struct {
		ID     string `uri:"id" binding:"required"`
		Name   string `json:"name" binding:"required,nefield=ID"`
		Active *bool  `json:"active"`
	}
	validator := &countValidator{StructValidator: binding.Validator}
	binding.Validator = validator
	t.Cleanup(func() { binding.Validator = validator.StructValidator })
	var calls atomic.Int32
	endpoint := route.Of("POST", "/users/:id", 200, "test.go:1", "Edit", func(_ context.Context, in edit) (string, error) {
		calls.Add(1)
		if in.Active == nil || *in.Active {
			return "", errors.New("false pointer lost")
		}
		return in.ID + ":" + in.Name, nil
	})
	s := serve(t, nil, spec{endpoint})
	const path = "/users/u1?id=u2&name=spoof"
	const valid = `{"name":"Ada","active":false}`
	for _, body := range []string{
		`{"id":"u2","name":"Ada"}`, `{"ID":"u2","name":"Ada"}`, `{"extra":true,"name":"Ada"}`,
		`{"Name":"Ada"}`, `["Ada"]`, `null`, valid + ` {}`, "",
	} {
		request(t, s, path, media, body, 400, "INVALID_ARGUMENT")
	}
	for _, body := range []string{`{"name":"Ada","name":"Eve"}`, `{"name":"Ada","n\u0061me":"Eve"}`, `{"name":null}`, `{"name":9}`} {
		request(t, s, path, media, body, 400, "INVALID_ARGUMENT", "name")
	}
	for _, ct := range []string{"", "text/plain", "application/json-invalid"} {
		request(t, s, path, ct, valid, 415, "UNSUPPORTED_MEDIA_TYPE")
	}
	if validator.calls.Load() != 0 {
		t.Fatal("validated before decoding finished")
	}
	request(t, s, path, media, `{"name":"u1"}`, 400, "INVALID_ARGUMENT", "name")
	if validator.calls.Load() != 1 || calls.Load() != 0 {
		t.Fatal("invalid input reached business or validation count wrong")
	}
	request(t, s, path, media, valid, 200, `"u1:Ada"`)
	if validator.calls.Load() != 2 || calls.Load() != 1 {
		t.Fatal("expected one validation per merged DTO")
	}
}

type repoSpy struct{ attempts atomic.Int32 }

func (r *repoSpy) Insert(_ context.Context, o orders.Order) (orders.Order, error) {
	r.attempts.Add(1)
	if o.Quantity == 3 {
		return orders.Order{}, orders.ErrConflict
	}
	o.ID = "1"
	return o, nil
}

type creatorSpy struct {
	svc   *orders.Service
	calls atomic.Int32
}

func (c *creatorSpy) Create(ctx context.Context, id string, n int) (orders.Order, error) {
	c.calls.Add(1)
	return c.svc.Create(ctx, id, n)
}

func TestT02Orders(t *testing.T) {
	repo := new(repoSpy)
	svc := &creatorSpy{svc: orders.NewService(users.NewModule().Lookup(), repo)}
	s := serve(t, nil, orders.NewModule(svc))
	const path = "/orders"
	request(t, s, path, media, `{`, 400, "INVALID_ARGUMENT")
	request(t, s, path, media, `{"quantity":1}`, 400, "INVALID_ARGUMENT", "user_id")
	for _, n := range []string{"0", "-1", "9223372036854775808", "1.2", `"2"`} {
		b := request(t, s, path, media, `{"user_id":"u1","quantity":`+n+`}`, 400, "INVALID_ARGUMENT", "quantity")
		if n == "0" && !strings.Contains(b, "quantity must be positive") {
			t.Fatal(b)
		}
	}
	if svc.calls.Load() != 0 || repo.attempts.Load() != 0 {
		t.Fatal("invalid order reached service")
	}
	request(t, s, path, media, `{"user_id":"missing","quantity":1}`, 404, "USER_NOT_FOUND")
	if repo.attempts.Load() != 0 {
		t.Fatal("missing user reached storage")
	}
	request(t, s, path, media, `{"user_id":"u1","quantity":3}`, 409, "ORDER_CONFLICT")
	request(t, s, path, media, `{"user_id":"u1","quantity":2}`, 201, `{"id":"1","user_id":"u1","quantity":2}`)
	if svc.calls.Load() != 3 || repo.attempts.Load() != 2 {
		t.Fatal("unexpected service or repository calls")
	}
}

const secret = "mock-key-34723"

func TestT07Recovery(t *testing.T) {
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(old)
	type input struct {
		Kind string `json:"kind"`
	}
	h := server.JSON(201, func(_ context.Context, in input) (string, error) {
		switch in.Kind {
		case "error":
			return secret, errors.New(secret)
		case "panic":
			panic(secret)
		}
		return "ok", nil
	})
	s := serve(t, []server.Native{
		{"POST", "/run", "test:1", h},
		{"POST", "/written", "test:2", func(c *gin.Context) { c.String(202, "done"); server.Fail(c, errors.New(secret)) }},
		{"POST", "/late", "test:3", func(c *gin.Context) { c.String(202, "done"); panic(secret) }},
	})
	for _, kind := range []string{"error", "panic"} {
		request(t, s, "/run?token="+secret, media, `{"kind":"`+kind+`"}`, 500, "INTERNAL")
	}
	for _, path := range []string{"/written", "/late"} {
		request(t, s, path, media, "", 202, "done")
	}
	request(t, s, "/run", media, `{"kind":"ok"}`, 201, `"ok"`)
	s.Close()
	if strings.Contains(logs.String(), secret) || strings.Count(logs.String(), "status=500") != 2 || strings.Count(logs.String(), "error_after_write=500") != 2 || !strings.Contains(logs.String(), "status=201") {
		t.Fatalf("unexpected logs: %s", logs.String())
	}
}
