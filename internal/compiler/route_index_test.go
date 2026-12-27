package compiler

import (
	"strings"
	"testing"
)

// Original pairwise predicate kept as an independent test oracle.
func legacyConflict(a, b string) bool {
	x, y := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < min(len(x), len(y)); i++ {
		if x[i] != y[i] {
			return strings.HasPrefix(x[i], ":") && strings.HasPrefix(y[i], ":")
		}
	}
	return len(x) == len(y)
}

func TestRouteIndexDifferential(t *testing.T) {
	var pool []endpoint
	for _, verb := range []string{"GET", "POST"} {
		for _, path := range []string{"/", "/a", "/a/", "/a/b", "/a/:id", "/a/:id/", "/a/:id/b", "/a/:key/c", "/a/:id/:x", "/a/:id/:y/d", "/:id", "/:key/a", "/中文/:名"} {
			pool = append(pool, endpoint{verb: verb, path: path})
		}
	}
	// Compare pointers into the input, so an error pointing at the wrong
	// earlier declaration fails even if the conflict itself is detected.
	for _, a := range pool {
		for _, b := range pool {
			for _, c := range pool {
				checkRouteSequence(t, []endpoint{a, b, c})
			}
		}
	}
}

func checkRouteSequence(t *testing.T, routes []endpoint) {
	t.Helper()
	index := routeIndex{}
	for i, r := range routes {
		var want *endpoint
		for j, prev := range routes[:i] {
			if prev.verb == r.verb && legacyConflict(prev.path, r.path) {
				want = &routes[j]
				break
			}
		}
		if got := index.add(&routes[i]); got != want {
			t.Fatalf("routes %v at %d: got %v, want %v", routes, i, got, want)
		}
		if want != nil {
			break
		}
	}
}

func TestRouteIndexBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name  string
		paths []string
		want  int // index of earlier declaration conflicting with the last path, or -1
	}{
		{"root", []string{"/", "/a", "/a/", "/"}, 0},
		{"static and parameter", []string{"/a/:id", "/a/search", "/a/:id/", "/a/:id/子"}, -1},
		{"earliest parameter", []string{"/a/search", "/a/:id/x", "/a/:id/y", "/a/:key/y"}, 1},
		{"exact duplicate", []string{"/a/:id/x", "/a/:id/y", "/a/:id/y"}, 1},
		{"nested parameter", []string{"/:a/x/:b", "/:a/y/:c", "/:a/y/:d/more"}, 1},
		{"deep", []string{strings.Repeat("/a", 1024) + "/:id", strings.Repeat("/a", 1024) + "/:key"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			index := routeIndex{}
			routes := make([]endpoint, len(tc.paths))
			for i, path := range tc.paths {
				routes[i] = endpoint{verb: "GET", path: path}
				var want *endpoint
				if i == len(routes)-1 && tc.want >= 0 {
					want = &routes[tc.want]
				}
				if got := index.add(&routes[i]); got != want {
					t.Fatalf("adding %s: got %v, want %v", path, got, want)
				}
			}
		})
	}
}
