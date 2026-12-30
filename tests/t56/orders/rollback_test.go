//go:build cgo

package orders

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"example.com/t56/products"
	"example.com/t56/settings"
)

// Observe the uncommitted order on the exact transaction passed to inventory.
type observingStock struct{ owner string }

func (s *observingStock) Reserve(ctx context.Context, tx *sql.Tx, sku string) error {
	if err := tx.QueryRowContext(ctx, "SELECT owner FROM orders WHERE id='pending'").Scan(&s.owner); err != nil {
		return err
	}
	return (&products.Inventory{}).Reserve(ctx, tx, sku)
}

func TestRollback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "orders.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`CREATE TABLE orders(id TEXT PRIMARY KEY, sku TEXT, owner TEXT);
 CREATE TABLE products(sku TEXT PRIMARY KEY, stock INTEGER);
 INSERT INTO products VALUES('book',0);`); err != nil {
		t.Fatal(err)
	}
	stock := &observingStock{}
	repo := SQLite{Config: &settings.Config{Database: path}, Inventory: stock}
	err = repo.Place(t.Context(), Order{Input: Input{ID: "pending", SKU: "book"}, Owner: "alice"})
	if !errors.Is(err, products.ErrSoldOut) || stock.owner != "alice" {
		t.Fatalf("inside tx: owner=%q err=%v", stock.owner, err)
	}
	var count int
	if err = db.QueryRow("SELECT count(*) FROM orders").Scan(&count); err != nil || count != 0 {
		t.Fatalf("after rollback: orders=%d err=%v", count, err)
	}
}
