package main

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"example.com/t56/orders"
	"example.com/t56/products"
	"example.com/t56/settings"
	"github.com/1111mp/nestix"
)

type fakeRepository struct{ placed []orders.Order }

func (r *fakeRepository) Place(_ context.Context, o orders.Order) error {
	r.placed = append(r.placed, o)
	return nil
}

func place(t *testing.T, h http.Handler, id string) {
	t.Helper()
	req := httptest.NewRequest("POST", "/orders/place", strings.NewReader(`{"id":"`+id+`","sku":"book"}`))
	req.Header.Set("Authorization", "Bearer buyer")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", id, w.Code, w.Body)
	}
}

func TestOrderOverrides(t *testing.T) {
	for _, id := range []string{"a", "b"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			cfg := &settings.Config{BuyerToken: "buyer", ReaderToken: "reader"}
			repo := &fakeRepository{}
			h, err := nestix.New(AppModule).TestHandler(
				nestix.OverrideProvider[*settings.Config](cfg),
				nestix.OverrideProvider[*orders.SQLite](repo),
			)
			if err != nil {
				t.Fatal(err)
			}
			place(t, h, id)
			want := orders.Order{Input: orders.Input{ID: id, SKU: "book"}, Owner: "alice"}
			if len(repo.placed) != 1 || repo.placed[0] != want {
				t.Fatalf("got %+v, want only %+v", repo.placed, want)
			}
		})
	}
}

type fakeStock struct{ sku string }

func (s *fakeStock) Reserve(_ context.Context, _ *sql.Tx, sku string) error {
	s.sku = sku
	return nil
}

// The real orders.SQLite consumes products.Stock across the module boundary.
func TestCrossModuleOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "orders.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE orders(id TEXT, sku TEXT, owner TEXT)"); err != nil {
		t.Fatal(err)
	}
	stock := &fakeStock{}
	h, err := nestix.New(AppModule).TestHandler(
		nestix.OverrideProvider[*settings.Config](&settings.Config{Database: path, BuyerToken: "buyer"}),
		nestix.OverrideProvider[*products.Inventory](stock),
	)
	if err != nil {
		t.Fatal(err)
	}
	place(t, h, "cross")
	if stock.sku != "book" {
		t.Fatalf("expected fake stock to reserve book, got %q", stock.sku)
	}
}
