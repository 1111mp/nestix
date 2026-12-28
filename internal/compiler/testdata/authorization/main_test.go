package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	app "github.com/1111mp/nestix"
	"github.com/1111mp/nestix/route"
	"shop.test/store/orders"
)

func TestAuthorization(t *testing.T) {
	application := app.New(Root)
	application.UseGlobalInterceptors(func(ctx context.Context, next route.Next) (any, error) {
		before := orders.Check(ctx)
		value, err := next()
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("%s/%s/%s", before, value, orders.Check(ctx)), nil
	})
	var address *net.AddrError
	if err := application.Listen("success"); !errors.As(err, &address) {
		t.Fatal(err)
	}
	server := httptest.NewServer(app.Probe)
	defer server.Close()
	client := server.Client()
	if os.Getenv("NESTIX_TEST_ASSEMBLY") == "legacy" {
		for _, path := range []string{"public", "admin"} {
			resp, err := client.Get(server.URL + "/orders/" + path)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil || resp.StatusCode != 403 || string(body) != `{"code":"MISSING_TARGET"}` {
				t.Fatalf("%s: %d %s %v", path, resp.StatusCode, body, err)
			}
		}
		return
	}
	var group sync.WaitGroup
	for round := range 8 {
		for index, test := range []struct {
			path, role, method string
			status             int
		}{
			{"admin", "admin", "Admin", 200},
			{"admin", "staff", "Admin", 403},
			{"list", "admin", "List", 403},
			{"list", "staff", "List", 200},
			{"public", "", "Public", 200},
			{"fail", "admin", "Fail", 409},
			{"panic", "admin", "Panic", 500},
		} {
			group.Go(func() {
				identifier := fmt.Sprintf("%d-%d", round, index)
				request, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+"/orders/"+test.path, nil)
				if err != nil {
					t.Error(err)
					return
				}
				request.Header.Set("X-Role", test.role)
				request.Header.Set("X-ID", identifier)
				response, err := client.Do(request)
				if err != nil {
					t.Error(err)
					return
				}
				defer response.Body.Close()
				body, err := io.ReadAll(response.Body)
				marker := test.method + ":" + identifier
				want := fmt.Sprintf(`{"code":%q}`, marker)
				switch test.status {
				case 200:
					want = fmt.Sprintf(`"%s/%s/%s"`, marker, marker, marker)
				case 403:
					want = fmt.Sprintf(`{"code":%q}`, test.method)
				}
				if err != nil || response.StatusCode != test.status || string(body) != want {
					t.Errorf("%s %s: got %d %s (%v), want %d %s", test.path, identifier, response.StatusCode, body, err, test.status, want)
				}
			})
		}
	}
	group.Wait()
}
