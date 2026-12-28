package auth

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestSessions(t *testing.T) {
	store, err := NewSessions(func(key string) (string, bool) { return "test-password", true })
	if err != nil {
		t.Fatal(err)
	}
	login := Login{Store: store}
	issue := func(user string) ticket {
		v, err := login.Create(t.Context(), credentials{user, "test-password"})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	check := func(v ticket) (context.Context, error) {
		return store.CanActivate(t.Context(), http.Header{"Cookie": {"session=" + v.Session}})
	}
	alice := issue("alice")
	reader := issue("reader")
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			ctx, err := check(alice)
			if err != nil || Current(ctx).Name != "alice" || Current(ctx).CSRF != alice.CSRF {
				t.Error("identity leaked")
			}
		})
		wg.Go(func() {
			_, err := login.Create(t.Context(), credentials{"reader", "test-password"})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if _, err := check(reader); err == nil {
		t.Fatal("stale session accepted")
	}
	store.active[alice.Session] = session{Identity{Name: "alice"}, time.Now().Add(-time.Second)}
	if _, err := check(alice); err == nil {
		t.Fatal("expired session accepted")
	}
}
