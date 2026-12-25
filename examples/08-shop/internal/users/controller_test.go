package users

import (
	"errors"
	"testing"

	"github.com/1111mp/gin-app/route"
)

func TestGet(t *testing.T) {
	c := &Controller{Service: &Service{}}
	got, err := c.Get(t.Context(), getInput{ID: "u1"})
	if err != nil || got.ID != "u1" {
		t.Fatalf("u1: got %+v, %v", got, err)
	}
	var public *route.Error
	if _, err := c.Get(t.Context(), getInput{ID: "missing"}); !errors.As(err, &public) || public.Status != 404 || public.Code != "USER_NOT_FOUND" {
		t.Fatalf("missing: got %v, want 404 USER_NOT_FOUND", err)
	}
}
