package launch

import (
	"encoding/json"
	"io"
	"os"
	"sync"
	"testing"
	"time"
)

func TestConcurrentAccessRecords(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	dev := &Development{pipe: w}
	const requests = 256
	go func() {
		defer dev.Close()
		var writers sync.WaitGroup
		for i := range requests {
			writers.Go(func() {
				dev.Record(Access{Method: "GET", Pattern: "/users/:id", Status: 200, Elapsed: time.Duration(i)})
			})
		}
		writers.Wait()
	}()
	seen := make(map[time.Duration]bool)
	decoder := json.NewDecoder(r)
	for {
		var a Access
		if err := decoder.Decode(&a); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if seen[a.Elapsed] || a.Method != "GET" || a.Status != 200 || a.Pattern != "/users/:id" {
			t.Fatal(a)
		}
		seen[a.Elapsed] = true
	}
	if len(seen) != requests {
		t.Fatalf("got %d records for %d requests", len(seen), requests)
	}
}
