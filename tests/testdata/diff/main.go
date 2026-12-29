package main

import (
	"log"
	"os"

	"github.com/1111mp/nestix"
	"shop.test/store/orders"
)

var Root = nestix.Module{Imports: []nestix.Module{orders.Module}}

func main() {
	if err := nestix.New(Root).Listen(os.Getenv("DIFF_ADDR")); err != nil {
		log.Fatal(err)
	}
}
