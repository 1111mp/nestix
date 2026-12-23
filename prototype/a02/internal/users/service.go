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

func (s *service) Exists(ctx context.Context, id string) (bool, error) {
	_, err := s.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (s *service) List(ctx context.Context, limit int) ([]User, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	all := []User{{ID: "u1"}}
	return all[:min(len(all), limit)], nil
}
