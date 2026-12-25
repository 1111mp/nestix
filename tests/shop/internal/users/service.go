package users

import (
	"context"
	"errors"
)

type User struct {
	ID string `json:"id"`
}

var ErrNotFound = errors.New("user not found")

type Lookup interface {
	Get(context.Context, string) (User, error)
}

// @Provider
type Service struct{}

func (s *Service) Get(ctx context.Context, id string) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}
	if id != "u1" {
		return User{}, ErrNotFound
	}
	return User{ID: id}, nil
}
