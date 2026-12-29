package orders

import (
	"context"
	"errors"
	"testing"

	"example.com/t56/users"
)

type fakeRepo struct {
	calls []Order
	err   error
}

func (r *fakeRepo) Place(_ context.Context, order Order) error {
	r.calls = append(r.calls, order)
	return r.err
}

func TestReplaceRepository(t *testing.T) {
	for _, failure := range []error{nil, errors.New("offline")} {
		repo := &fakeRepo{err: failure}
		c := Controller{User: &users.Identity{Account: "unit-buyer", Role: "buyer"}, Repo: repo}
		in := Input{ID: "unit", SKU: "demo"}
		got, err := c.Create(t.Context(), in)
		want := Order{Input: in, Owner: "unit-buyer"}
		if err != failure || len(repo.calls) != 1 || repo.calls[0] != want || (failure == nil && got != want) {
			t.Fatalf("order=%v calls=%v err=%v", got, repo.calls, err)
		}
	}
}
