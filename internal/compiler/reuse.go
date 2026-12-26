package compiler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

// BusinessEdit compares both revisions. Keep declarations, annotations and
// every byte outside eligible bodies, including whitespace and directives.
func BusinessEdit(path, before, after string) bool {
	if !strings.HasSuffix(path, ".go") || before == after {
		return false
	}
	old := skeleton(before)
	return old != nil && bytes.Equal(old, skeleton(after))
}

func skeleton(src string) []byte {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	file := fset.File(f.Pos())
	var buf bytes.Buffer
	start := 0
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 || fn.Body == nil {
			continue
		}
		typ := fn.Recv.List[0].Type
		if ptr, ok := typ.(*ast.StarExpr); ok {
			typ = ptr.X
		}
		id, ok := typ.(*ast.Ident)
		if !ok || !(strings.HasSuffix(id.Name, "Service") || strings.HasSuffix(id.Name, "Controller")) {
			continue
		}
		if !ordinary(fn.Body) {
			continue
		}
		for _, c := range f.Comments {
			if c.Pos() > fn.Body.Lbrace && c.Pos() < fn.Body.Rbrace {
				return nil
			}
		}
		buf.WriteString(src[start : file.Offset(fn.Body.Lbrace)+1])
		buf.WriteByte(0) // NUL cannot appear in valid Go source.
		start = file.Offset(fn.Body.Rbrace)
	}
	buf.WriteString(src[start:])
	return buf.Bytes()
}

// Keep in sync with analyzer.index and sourceHints.record. Even a change to
// a local constant can affect a later registration in the same method.
func ordinary(body *ast.BlockStmt) bool {
	for node := range ast.Preorder(body) {
		switch n := node.(type) {
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE {
				return false
			}
		case *ast.RangeStmt:
			if n.Tok == token.ASSIGN {
				return false
			}
		case *ast.UnaryExpr:
			if _, literal := ast.Unparen(n.X).(*ast.CompositeLit); n.Op == token.AND && !literal {
				return false
			}
		case *ast.Ident:
			switch n.Name {
			case "copy", "clear", "SetGlobalPrefix", "RegisterAlias", "RegisterValidation", "RegisterValidationCtx":
				return false
			}
		}
	}
	return true
}

// A workspace or local replacement may introduce editable inputs outside the
// monitor. Do not trust snapshots in those modes or with custom build flags.
func isolated(ctx context.Context, dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}
	m, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return false
	}
	for _, r := range m.Replace {
		if r.New.Version == "" {
			return false
		}
	}
	cmd := exec.CommandContext(ctx, "go", "env", "GOWORK", "GOFLAGS")
	cmd.Dir = dir
	out, err := cmd.Output()
	work, flags, ok := strings.Cut(string(out), "\n")
	return err == nil && ok && (strings.TrimSpace(work) == "" || strings.TrimSpace(work) == "off") && strings.TrimSpace(flags) == ""
}

func digest(src []byte) string { return fmt.Sprintf("%x", sha256.Sum256(src)) }

func cachedAssembly(dir, key string) []byte {
	base := filepath.Join(dir, ".nestix")
	gen := filepath.Join(base, "generated")
	dst, spec := filepath.Join(gen, "assembly.go"), filepath.Join(gen, "overlay.json")
	for _, p := range []string{base, gen, dst, spec} {
		directory := p == base || p == gen
		info, err := os.Lstat(p)
		if err != nil || directory && !info.IsDir() || !directory && !info.Mode().IsRegular() {
			return nil
		}
	}
	data, err := os.ReadFile(spec)
	if err != nil || !bytes.Equal(data, overlay(".nestix/generated/assembly.go")) {
		return nil
	}
	src, err := os.ReadFile(dst)
	if err != nil || digest(src) != key {
		return nil
	}
	return src
}
