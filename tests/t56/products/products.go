package products

import (
	"context"
	"database/sql"
	"errors"

	"github.com/1111mp/nestix"
)

var ErrSoldOut = errors.New("out of stock")

type Stock interface {
	Reserve(context.Context, *sql.Tx, string) error
}

type Inventory struct{}

func (*Inventory) Reserve(ctx context.Context, tx *sql.Tx, sku string) error {
	result, err := tx.ExecContext(ctx, "UPDATE products SET stock=stock-1 WHERE sku=? AND stock>0", sku)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrSoldOut
	}
	return nil
}

var Module = nestix.Module{Providers: []any{Inventory{}}, Exports: []any{nestix.Export[Stock]()}}
