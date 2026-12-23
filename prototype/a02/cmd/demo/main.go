package main

import (
	"log"
	"net/http"
	"time"

	"github.com/1111mp/gin-app/prototype/a02/internal/catalog"
	"github.com/1111mp/gin-app/prototype/a02/internal/orders"
	"github.com/1111mp/gin-app/prototype/a02/internal/users"
	"github.com/1111mp/gin-app/prototype/a02/server"
)

func main() {
	u := users.NewModule()
	svc := orders.NewService(u.Lookup(), orders.NewMemoryRepository())
	app, err := server.Build(nil, u, catalog.NewModule(), orders.NewModule(svc))
	if err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{Addr: "127.0.0.1:8080", Handler: app.Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
