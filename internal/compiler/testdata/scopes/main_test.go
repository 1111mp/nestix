package main

import (
	"errors"
	"fmt"
	app "github.com/1111mp/nestix"
	"net"
	"net/http/httptest"
	"runtime"
	"shop.test/store/orders"
	"strconv"
	"sync"
	"testing"
)

func TestScope(t *testing.T) {
	var addr *net.AddrError
	if err := app.New(Root).Listen("success"); !errors.As(err, &addr) {
		t.Fatal(err)
	}
	if orders.Requests.Load() != 0 || orders.Logs.Load() != 1 || orders.Singles.Load() != 1 {
		t.Fatal("unexpected startup construction")
	}
	call := func(id string, status int) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/scope/probe", nil)
		r.Header.Set("ID", id)
		app.Probe.ServeHTTP(w, r)
		if w.Code != status || status == 200 && w.Body.String() != strconv.Quote(id+"/1") {
			t.Errorf("%s: %d %s", id, w.Code, w.Body.String())
		}
	}
	var wg sync.WaitGroup
	for i := range 128 {
		wg.Go(func() { call(strconv.Itoa(i), 200) })
	}
	wg.Wait()
	var held []orders.Probe
	for id, status := range map[string]int{"deny": 403, "panic": 500, "error": 409, "factory": 503, "ok": 200} {
		call(id, status)
		select {
		case probe := <-orders.Saved:
			held = append(held, probe)
		default:
			t.Fatal("missing request probe", id)
		}
	}
	if orders.Requests.Load() != 133 || orders.Controllers.Load() != 131 || orders.Logs.Load() != 263 || orders.Singles.Load() != 1 {
		t.Fatal(orders.Requests.Load(), orders.Controllers.Load(), orders.Logs.Load(), orders.Singles.Load())
	}
	var m runtime.MemStats
	for batch := range 4 {
		for i := range 1000 {
			call(fmt.Sprint(batch, "-", i), 200)
		}
		runtime.GC()
		runtime.ReadMemStats(&m)
		t.Logf("requests=%d heap=%d objects=%d", orders.Requests.Load(), m.HeapAlloc, m.HeapObjects)
	}
	for _, p := range held {
		if p.Value.Value() != nil {
			t.Fatal("request object retained")
		}
	}
	runtime.KeepAlive(held)
}
