package compiler

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/1111mp/nestix/route"
)

func responseFixture(t *testing.T) string {
	t.Helper()
	dir := fixture(t)
	for _, file := range []string{"main.go", "main_test.go", "orders/module.go"} {
		write(t, dir, file, readSource(t, filepath.Join("testdata/response", file)))
	}
	return dir
}

func TestLayoutResponse(t *testing.T) {
	checkHTTPAssembly(t, responseFixture(t), 1)
}

func TestLayoutResponseCache(t *testing.T) {
	for _, tc := range []struct{ name, old, new string }{
		{"HttpCode", "@HttpCode 201", "@HttpCode 202"},
		{"Header", "@Header X-Result created", "@Header X-Result saved"},
		{"Redirect", "@Redirect /r/new 307", "@Redirect /r/next 307"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkAnnotationCache(t, responseFixture, tc.old, tc.new) })
	}
}

func TestResponseDiagnostics(t *testing.T) {
	for _, s := range []string{"@HttpCode 000", "@HttpCode 404", "@HttpCode 201;@Redirect /new", "@Redirect //host", "@Redirect /%2fhost", "@Redirect /new 200", "@Header Bad: value", "@Header Content-Length 2", "@Header X-A hello;@Header x-a again", "@Header X-Test hello\rInjected: 1"} {
		var v route.Response
		var err error
		for _, line := range strings.Split(s, ";") {
			err = parseResponse(&v, strings.Fields(line), line)
			if err != nil {
				break
			}
		}
		if err == nil {
			t.Error(s)
		}
	}
}
