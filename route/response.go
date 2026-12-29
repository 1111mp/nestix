package route

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/http/httpguts"
)

// Response describes static success-only HTTP metadata.
type Response struct {
	Status   int
	Redirect string
	Headers  [][2]string
}

// WithResponse sets the success response for a route. The zero value sends JSON with status 200.
func (r Route) WithResponse(v Response) Route {
	r.Response = v
	return r
}

// Validate checks both compiled annotations and handwritten routes.
func (v Response) Validate() error {
	if v.Redirect != "" {
		switch v.Status {
		case 301, 302, 303, 307, 308:
		default:
			return fmt.Errorf("invalid @Redirect status %d", v.Status)
		}
		u, err := url.ParseRequestURI(v.Redirect)
		if err != nil || !strings.HasPrefix(v.Redirect, "/") ||
			strings.HasPrefix(v.Redirect, "//") || strings.ContainsAny(v.Redirect, "\\# \r\n\t") ||
			strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\\r\n") {
			return fmt.Errorf("@Redirect requires a local absolute path")
		}
	} else if v.Status != 0 && (v.Status < 200 || v.Status > 299) {
		return fmt.Errorf("@HttpCode requires a 2xx status")
	}
	seen := map[string]bool{}
	for _, h := range v.Headers {
		k := http.CanonicalHeaderKey(h[0])
		if !httpguts.ValidHeaderFieldName(k) || !httpguts.ValidHeaderFieldValue(h[1]) || strings.TrimSpace(h[1]) == "" || seen[k] {
			return fmt.Errorf("invalid or duplicate @Header %q", k)
		}
		switch k {
		case "Content-Length", "Transfer-Encoding", "Content-Encoding", "Content-Type", "Connection", "Trailer", "Upgrade", "Keep-Alive", "Te", "Proxy-Connection", "Location":
			return fmt.Errorf("reserved @Header %q", k)
		}
		seen[k] = true
	}
	return nil
}
