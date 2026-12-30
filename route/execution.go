package route

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
)

// Target identifies a controller by its non-pointer Go type and optionally an exported method.
type Target struct {
	Type   reflect.Type
	Method string
}

func controllerTarget(typ reflect.Type) Target {
	if typ != nil && typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	return Target{Type: typ}
}

// Controller returns the same target for T and *T.
func Controller[T any]() Target {
	return controllerTarget(reflect.TypeFor[T]())
}

// Handler selects a method. NewReflector rejects empty and unknown method names.
func (target Target) Handler(method string) Target {
	if method == "" {
		return Target{}
	}
	target.Method = method
	return target
}

// WithHandler associates a generated endpoint with its controller method.
func (endpoint Route) WithHandler(controller any, method string) Route {
	endpoint.Handler = controllerTarget(reflect.TypeOf(controller)).Handler(method)
	return endpoint.WithReflector(endpoint.routeReflector())
}

type executionKey struct{}

// ExecutionContext describes an HTTP endpoint after middleware has run.
type ExecutionContext struct {
	reflector *Reflector
	handler   Target
	pattern   string
	request   *requestSnapshot
	ctx       context.Context
}

type parentContext interface{ context.Context }

// Generated routes share immutable metadata across requests. Handler is
// public, so a copied route may have been edited after construction.
type endpointMetadata struct {
	handler   Target
	reflector *Reflector
}

func (endpoint *Route) routeReflector() *Reflector {
	if endpoint.metadata == nil {
		return nil
	}
	return endpoint.metadata.reflector
}

func (endpoint *Route) snapshotMetadata() *endpointMetadata {
	if endpoint.metadata != nil && endpoint.metadata.handler == endpoint.Handler {
		return endpoint.metadata
	}
	if endpoint.metadata == nil && endpoint.Handler == (Target{}) {
		return &legacyMetadata
	}
	return &endpointMetadata{handler: endpoint.Handler, reflector: endpoint.routeReflector()}
}

var legacyMetadata endpointMetadata

type protocol struct {
	name         string
	major, minor int
}

var standardProtocols = [...]protocol{
	{"HTTP/1.0", 1, 0}, {"HTTP/1.1", 1, 1}, {"HTTP/2.0", 2, 0}, {"HTTP/3.0", 3, 0},
}

func snapshotProtocol(r *http.Request) *protocol {
	for i := range standardProtocols {
		p := &standardProtocols[i]
		if r.ProtoMajor == p.major && r.ProtoMinor == p.minor && r.Proto == p.name {
			return p
		}
	}
	return &protocol{r.Proto, r.ProtoMajor, r.ProtoMinor}
}

// Store only the fields exposed by Request. The URL and headers must be
// copied before guards run, even when no guard ends up reading them.
type requestSnapshot struct {
	parentContext
	metadata                             *endpointMetadata
	pattern                              string
	method, host, remoteAddr, requestURI string
	proto                                *protocol

	// Ordinary origin-form URLs need only Path and RawQuery. Preserve
	// every field of unusual URLs (including RawPath and ForceQuery).
	path, query string
	fullURL     *url.URL
	hasURL      bool
	smallHeader bool // Non-nil, empty or stored in pairs.
	pairCount   uint8
	counts      [mediumHeaders]uint8 // Values per field, in map iteration order.
	headers     any                  // *[2]headerPair, *[4]headerPair or *packedHeaders
}

// Keep the context and its immutable metadata in one allocation.
func (s *requestSnapshot) Value(key any) any {
	if _, ok := key.(executionKey); ok {
		return s
	}
	return s.parentContext.Value(key)
}

// Never format captured headers when logging a context.
func (*requestSnapshot) String() string     { return "route.RequestContext" }
func (s *requestSnapshot) GoString() string { return s.String() }

const (
	inlineHeaders = 2
	mediumHeaders = 4
)

type headerPair struct{ name, value string }

type packedHeaders struct {
	fields []headerField
	values []string
}

type headerField struct {
	name  string
	count int // -1 preserves nil slices, distinct from empty slices.
}

// Copy Userinfo too: a caller can overwrite the value through its pointer.
func snapshotURL(u url.URL) url.URL {
	if u.User != nil {
		user := *u.User
		u.User = &user
	}
	return u
}

// Pack values in field order so each Request needs just one slice copy
// and no map iteration over the original headers.
func (s *packedHeaders) captureHeaders(h http.Header) {
	n := 0
	for _, values := range h {
		n += len(values)
	}
	s.values = make([]string, 0, n)
	s.fields = make([]headerField, 0, len(h))
	for name, values := range h {
		count := len(values)
		if values == nil {
			count = -1
		}
		s.fields = append(s.fields, headerField{name, count})
		s.values = append(s.values, values...)
	}
}

func (s *packedHeaders) headers() http.Header {
	h := make(http.Header, len(s.fields))
	values := make([]string, len(s.values))
	copy(values, s.values)
	for _, f := range s.fields {
		n := f.count
		if n < 0 {
			h[f.name] = nil
			continue
		}
		// Appending to one header must not overwrite the next header.
		h[f.name] = values[:n:n]
		values = values[n:]
	}
	return h
}

// Pack up to four values in one pass. A field name is stored only at
// its first value. Nil and empty slices retain the general representation.
func captureRequest(h http.Header) *requestSnapshot {
	if len(h) == 0 {
		return &requestSnapshot{smallHeader: h != nil}
	}
	if len(h) <= mediumHeaders {
		var pairs [mediumHeaders]headerPair
		var counts [mediumHeaders]uint8
		n := 0
		for name, values := range h {
			if len(values) == 0 || len(values) > mediumHeaders-n {
				return capturePacked(h)
			}
			counts[n] = uint8(len(values))
			pairs[n].name = name
			for _, value := range values {
				pairs[n].value = value
				n++
			}
		}
		var snapshot *requestSnapshot
		if n <= inlineHeaders {
			s := &struct {
				requestSnapshot
				storage [inlineHeaders]headerPair
			}{storage: [inlineHeaders]headerPair(pairs[:inlineHeaders])}
			snapshot = &s.requestSnapshot
			snapshot.headers = &s.storage
		} else {
			s := &struct {
				requestSnapshot
				storage [mediumHeaders]headerPair
			}{storage: pairs}
			snapshot = &s.requestSnapshot
			snapshot.headers = &s.storage
		}
		snapshot.pairCount, snapshot.smallHeader, snapshot.counts = uint8(n), true, counts
		return snapshot
	}
	return capturePacked(h)
}

func capturePacked(h http.Header) *requestSnapshot {
	s := new(struct {
		requestSnapshot
		storage packedHeaders
	})
	s.headers = &s.storage
	s.storage.captureHeaders(h)
	return &s.requestSnapshot
}

// RequestContext captures request metadata before the first guard runs.
func (endpoint Route) RequestContext(request *http.Request, pattern string) context.Context {
	s := captureRequest(request.Header)
	s.parentContext = request.Context()
	s.metadata, s.pattern = endpoint.snapshotMetadata(), pattern
	s.method, s.host, s.remoteAddr = request.Method, request.Host, request.RemoteAddr
	s.requestURI, s.proto = request.RequestURI, snapshotProtocol(request)
	if u := request.URL; u != nil {
		s.hasURL = true
		if *u == (url.URL{Path: u.Path, RawQuery: u.RawQuery}) {
			s.path, s.query = u.Path, u.RawQuery
		} else {
			copyURL := snapshotURL(*u)
			s.fullURL = &copyURL
		}
	}
	return s
}

// ExecutionFrom also succeeds for legacy routes. Check HasHandler before authorization.
func ExecutionFrom(ctx context.Context) (ExecutionContext, bool) {
	s, ok := ctx.Value(executionKey{}).(*requestSnapshot)
	if !ok {
		return ExecutionContext{}, false
	}
	return ExecutionContext{reflector: s.metadata.reflector, handler: s.metadata.handler, pattern: s.pattern, request: s, ctx: ctx}, true
}

// HasHandler reports whether the route supplied a controller and method.
func (execution ExecutionContext) HasHandler() bool {
	return execution.handler.Type != nil && execution.handler.Method != ""
}

func (execution ExecutionContext) Type() string { return "http" }

func (execution ExecutionContext) Controller() Target {
	return Target{Type: execution.handler.Type}
}

func (execution ExecutionContext) Handler() Target { return execution.handler }

func (execution ExecutionContext) Pattern() string { return execution.pattern }

// Request returns an independent snapshot with the caller's context, no body
// and no access to the response writer.
func (execution ExecutionContext) Request() *http.Request {
	var h http.Header
	if execution.request.smallHeader {
		h = make(http.Header)
	}
	r := execution.requestView(h)
	return &r
}

// Keep Request small enough to inline. Returning by value lets the caller
// keep both the request and its small header map on the stack for reads
// such as Request().Header.Get(...). Escaping views still own their data.
func (execution ExecutionContext) requestView(h http.Header) http.Request {
	s := execution.request
	r := *new(http.Request).WithContext(execution.ctx)
	r.Header = h
	r.Method, r.Host, r.RemoteAddr = s.method, s.host, s.remoteAddr
	r.RequestURI, r.Proto = s.requestURI, s.proto.name
	r.ProtoMajor, r.ProtoMinor = s.proto.major, s.proto.minor
	r.Pattern, r.Body = s.pattern, http.NoBody
	var pairs []headerPair
	var values []string
	switch headers := s.headers.(type) {
	case *[inlineHeaders]headerPair:
		view := new(struct {
			uri    url.URL
			values [inlineHeaders]string
		})
		r.URL, pairs, values = &view.uri, headers[:s.pairCount], view.values[:]
	case *[mediumHeaders]headerPair:
		view := new(struct {
			uri    url.URL
			values [mediumHeaders]string
		})
		r.URL, pairs, values = &view.uri, headers[:s.pairCount], view.values[:]
	case *packedHeaders:
		r.Header = headers.headers()
	}
	for i := 0; i < len(pairs); {
		end := i + int(s.counts[i])
		name := pairs[i].name
		r.Header[name] = values[i:end:end]
		for ; i < end; i++ {
			values[i] = pairs[i].value
		}
	}
	if !s.hasURL {
		r.URL = nil
	} else if r.URL == nil {
		r.URL = new(url.URL)
	}
	if s.fullURL != nil {
		*r.URL = snapshotURL(*s.fullURL)
	} else if r.URL != nil {
		r.URL.Path, r.URL.RawQuery = s.path, s.query
	}
	return r
}

// WithReflector attaches generated controller and handler metadata at startup.
func (endpoint Route) WithReflector(r *Reflector) Route {
	endpoint.metadata = &endpointMetadata{handler: endpoint.Handler, reflector: r}
	return endpoint
}

// Reflector returns the application metadata, or nil without generated decorators.
func (execution ExecutionContext) Reflector() *Reflector { return execution.reflector }
