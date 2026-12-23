package users

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/1111mp/gin-app/prototype/a02/server"
)

type listSpy struct {
	service
	calls, limit atomic.Int64
}

func (s *listSpy) List(_ context.Context, n int) ([]User, error) {
	s.calls.Add(1)
	s.limit.Store(int64(n))
	return []User{}, nil
}
func TestR09List(t *testing.T) {
	spy := new(listSpy)
	app, err := server.Build(nil, &Module{h: Controller{svc: spy}})
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(app.Handler())
	defer s.Close()
	for _, tc := range []struct {
		query string
		want  int64
	}{
		{"", 20}, {"?limit=0", 20}, {"?limit=5&ignore=1", 5}, {"?limit=100", 100},
		{"?limit=101", 0}, {"?limit=abc", 0}, {"?limit=1&limit=2", 0}, {"?limit=-1", 0}, {"?limit=", 0},
	} {
		spy.calls.Store(0)
		resp, err := s.Client().Get(s.URL + "/users" + tc.query)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		id := resp.Header.Get("X-Request-ID")
		if err != nil || id == "" {
			t.Fatal(err, id)
		}
		if tc.want == 0 {
			if resp.StatusCode != 400 || spy.calls.Load() != 0 || !strings.Contains(string(b), `"fields":["limit"]`) || !strings.Contains(string(b), id) || !strings.Contains(string(b), "INVALID_ARGUMENT") {
				t.Fatalf("%s: %d %s calls=%d", tc.query, resp.StatusCode, b, spy.calls.Load())
			}
		} else if resp.StatusCode != 200 || spy.calls.Load() != 1 || spy.limit.Load() != tc.want {
			t.Fatalf("%s: %d %s calls=%d limit=%d", tc.query, resp.StatusCode, b, spy.calls.Load(), spy.limit.Load())
		}
	}
}
