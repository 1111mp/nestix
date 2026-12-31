package main

import (
	"fmt"
	"github.com/1111mp/nestix/internal/compiler"
	"os"
)

func main() {
	dir, _ := os.Getwd()
	path, err := compiler.Generate(dir)
	if err != nil {
		panic(err)
	}
	fmt.Println(path)
}
