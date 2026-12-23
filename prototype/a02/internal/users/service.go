package users

import (
	"context"
	"errors"
)

type User struct {
	ID string `json:"id"`
}
type service struct{}

var ErrNotFound = errors.New("USER_NOT_FOUND")

func (*service) Get(ctx context.Context, id string) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}
	if id != "u1" {
		return User{}, ErrNotFound
	}
	return User{ID: id}, nil
}
