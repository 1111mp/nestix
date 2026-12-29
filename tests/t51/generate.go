//go:build ignore

// Capture the compiler's nodes without calling the process-wide InstallV1.
package main

import (
	"bytes"
	"go/format"
	"log"
	"os"

	"github.com/1111mp/nestix/internal/compiler"
)

func main() {
	if _, err := compiler.Generate("."); err != nil {
		log.Fatal(err)
	}
	src, err := os.ReadFile(".nestix/generated/assembly.go")
	if err != nil {
		log.Fatal(err)
	}
	before, body, ok := bytes.Cut(src, []byte("func init() {\n\tnestix.InstallV1("))
	nodes, closed := bytes.CutSuffix(body, []byte(")\n}\n"))
	if !ok || !closed {
		log.Fatal("unexpected InstallV1 wrapper")
	}
	out, err := format.Source([]byte(string(before) + "func generatedNodes() []nestix.NodeV1 { return " + string(nodes) + "}\n"))
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile("graph_test.go", out, 0644); err != nil {
		log.Fatal(err)
	}
}
