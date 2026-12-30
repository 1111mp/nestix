package orders

import (
	"context"
	"database/sql"

	"example.com/t56/products"
	"example.com/t56/settings"
	"example.com/t56/users"
	"github.com/1111mp/nestix"
	_ "github.com/mattn/go-sqlite3"
)

type Input struct {
	ID  string `json:"id" binding:"required"`
	SKU string `json:"sku" binding:"required"`
}
type Order struct {
	Input
	Owner string `json:"owner"`
}

type Repository interface {
	Place(context.Context, Order) error
}

type SQLite struct {
	Config    *settings.Config `inject:""`
	Inventory products.Stock   `inject:""`
}

func (r *SQLite) Place(ctx context.Context, o Order) error {
	db, err := sql.Open("sqlite3", r.Config.Database)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Write first so failed reservations exercise rollback of a real row.
	if _, err = tx.ExecContext(ctx, "INSERT INTO orders(id,sku,owner) VALUES(?,?,?)", o.ID, o.SKU, o.Owner); err != nil {
		return err
	}
	if err = r.Inventory.Reserve(ctx, tx, o.SKU); err != nil {
		return err
	}
	return tx.Commit()
}

// @Controller /orders
type Controller struct {
	User *users.Identity `inject:""`
	Repo Repository      `inject:""`
}

// @POST /place
// @UseGuards BuyerGuard
func (c *Controller) Create(ctx context.Context, in Input) (Order, error) {
	o := Order{Input: in, Owner: c.User.Account}
	return o, c.Repo.Place(ctx, o)
}

var Module = nestix.Module{
	Imports:   []nestix.Module{users.Module, products.Module},
	Providers: []any{SQLite{}}, Controllers: []any{Controller{}},
}
