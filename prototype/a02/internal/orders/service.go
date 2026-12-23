package orders

import (
	"context"
	"errors"
	"strconv"
	"sync"
)

type Order struct {
	ID       string `json:"id"`
	UserID   string `json:"user_id"`
	Quantity int    `json:"quantity"`
}

var ErrUser = errors.New("user missing")
var ErrConflict = errors.New("order conflict")

type UserLookup interface {
	Exists(context.Context, string) (bool, error)
}
type Repository interface {
	Insert(context.Context, Order) (Order, error)
}
type Service struct {
	users UserLookup
	repo  Repository
}

func NewService(users UserLookup, repo Repository) *Service { return &Service{users, repo} }
func (s *Service) Create(ctx context.Context, id string, n int) (Order, error) {
	ok, err := s.users.Exists(ctx, id)
	if err != nil {
		return Order{}, err
	}
	if !ok {
		return Order{}, ErrUser
	}
	return s.repo.Insert(ctx, Order{UserID: id, Quantity: n})
}

type memoryRepository struct {
	mu     sync.Mutex
	orders []Order
}

func NewMemoryRepository() Repository { return &memoryRepository{} }
func (r *memoryRepository) Insert(ctx context.Context, o Order) (Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Order{}, err
	}
	o.ID = strconv.Itoa(len(r.orders) + 1)
	r.orders = append(r.orders, o)
	return o, nil
}
