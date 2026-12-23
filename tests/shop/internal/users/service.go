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

type service struct {
	users map[string]User
}

func NewService() *service {
	return &service{users: map[string]User{"u1": {ID: "u1"}}}
}

func (s *service) Get(ctx context.Context, id string) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}
	u, ok := s.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}
