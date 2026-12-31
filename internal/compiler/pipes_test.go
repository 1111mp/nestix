package compiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pipeFixture(t *testing.T) string {
	t.Helper()
	dir := fixture(t)
	write(t, dir, "main.go", guardRoot)
	write(t, dir, "orders/module.go", `package orders
import (
"context";app "github.com/1111mp/nestix";"github.com/1111mp/nestix/route")
type Limit struct{}
func NewLimit()*Limit{return &Limit{}}
type Parse struct{ Limit *Limit `+"`inject:\"\"`"+` }
func (*Parse) Transform(ctx context.Context,v any,m route.ArgumentMetadata)error{return nil}
type Trim struct{}
func (*Trim) Transform(context.Context,any,route.ArgumentMetadata)error{return nil}
type Upper struct{Trim}
type Guard struct{}
var Module=app.Module{Providers:[]any{NewLimit},Controllers:[]any{Controller{}}}
// @Controller /r
// @UsePipes Trim, Upper
type Controller struct{}
// @GET /list
// @UsePipes Parse
func (*Controller) List(context.Context,struct{})(string,error){return "",nil}
`)
	return dir
}

func TestPipeDiagnostics(t *testing.T) {
	dir := pipeFixture(t)
	const file = "orders/module.go"
	src := readSource(t, filepath.Join(dir, file))
	for _, tc := range []struct{ name, old, new, at, want string }{
		{"typo", "@UsePipes Parse", "@UsePipe Parse", "@UsePipe Parse", "unsupported annotation"},
		{"empty", "@UsePipes Parse", "@UsePipes", "@UsePipes\n", "invalid @UsePipes"},
		{"missing", "@UsePipes Trim, Upper", "@UsePipes Trimm", "@UsePipes Trimm", "missing or invisible provider"},
		{"type", "@UsePipes Parse", "@UsePipes Guard", "@UsePipes Guard", "does not implement route.PipeTransform"},
		{"signature", "m route.ArgumentMetadata", "m *route.ArgumentMetadata", "@UsePipes Parse", "does not implement route.PipeTransform"},
		{"dependency", "[]any{NewLimit}", "[]any{}", "@UsePipes Parse", "missing provider"},
		{"global", "[]any{NewLimit}", "[]any{app.GlobalPipe(Guard{})}", "app.GlobalPipe", "does not implement route.PipeTransform"},
		{"hidden", "@UsePipes Parse", "@UsePipes shared.Hidden", "@UsePipes shared.Hidden", "missing or invisible provider"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edited := strings.Replace(src, tc.old, tc.new, 1)
			if tc.name == "hidden" {
				write(t, dir, "shared/module.go", `package shared
import (
"context"; app "github.com/1111mp/nestix"; "github.com/1111mp/nestix/route")
type Hidden struct{}
func (*Hidden) Transform(context.Context,any,route.ArgumentMetadata)error{return nil}
var Module=app.Module{Providers:[]any{Hidden{}}}
`)
				edited = strings.NewReplacer("import (", "import (\n\"shop.test/store/shared\"", "app.Module{Providers:", "app.Module{Imports:[]app.Module{shared.Module},Providers:").Replace(edited)
			}
			before, _, found := strings.Cut(edited, tc.at)
			if !found || edited == src {
				t.Fatal("missing fixture marker")
			}
			loc := fmt.Sprintf("module.go:%d:", strings.Count(before, "\n")+1)
			write(t, dir, file, edited)
			g, err := Analyze(dir)
			for _, modular := range []bool{false, true} {
				result := err
				if result == nil {
					_, result = g.renderFiles(nil, modular)
				}
				if result == nil || !strings.Contains(result.Error(), loc) || !strings.Contains(result.Error(), tc.want) {
					t.Fatalf("want %s %s, got %v", loc, tc.want, result)
				}
			}
		})
	}
}

func TestLayoutPipeCache(t *testing.T) {
	checkAnnotationCache(t, pipeFixture, "@UsePipes Trim, Upper", "@UsePipes Trim")
}

func checkAnnotationCache(t *testing.T, setup func(*testing.T) string, old, replacement string) {
	t.Helper()
	for _, layout := range []string{"single", "modular"} {
		t.Run(layout, func(t *testing.T) {
			modular := layout == "modular"
			dir := setup(t)
			const file = "orders/module.go"
			path := filepath.Join(dir, file)
			src := readSource(t, path)
			edited := strings.Replace(src, old, replacement, 1)
			if edited == src || BusinessEdit(file, src, edited) {
				t.Fatal("annotation edit bypassed generation")
			}
			var snap Snapshot
			g, err := loadSnapshot(t.Context(), dir, &snap)
			if err != nil || snap.Entry == "" {
				t.Fatalf("snapshot: %v", err)
			}
			var prior string
			for _, edit := range []string{"", file, "main.go"} {
				if edit != "" {
					changed := filepath.Join(dir, edit)
					if edit == file {
						write(t, dir, file, edited)
					} else {
						write(t, dir, edit, readSource(t, changed)+"\n// unrelated\n")
					}
					dirty := snap.affected([]string{changed})
					if dirty["shop.test/store/orders"] != (edit == file) {
						t.Fatal(dirty)
					}
					g, err = snap.reload(t.Context(), dirty)
					if err != nil || g == nil {
						t.Fatalf("reload: %v", err)
					}
				}
				files, err := g.renderFiles(nil, modular)
				if err != nil {
					t.Fatal(err)
				}
				key := files.key(modular)
				if (prior == key) != (edit == "main.go") {
					t.Fatalf("unexpected digest after %q", edit)
				}
				// An unrelated edit must reuse the existing assembly without republishing.
				if key != prior {
					if _, err = publishFiles(t.Context(), dir, files, os.DevNull, modular); err != nil {
						t.Fatal(err)
					}
				}
				current := Snapshot{Digest: key, AssemblyVersion: assemblyVersion}
				stale := Snapshot{Digest: key, AssemblyVersion: assemblyVersion - 1}
				if current.cachedFiles(dir, modular) == nil || stale.cachedFiles(dir, modular) != nil || edit == file && readCache(dir, prior, modular) != nil {
					t.Fatal("stale annotation cache")
				}
				prior = key
			}
		})
	}
}
