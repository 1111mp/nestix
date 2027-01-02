package runtime

import (
	"errors"
	"time"
)

// HTTPOptions configures the application-owned HTTP server. Fields retain
// net/http.Server semantics; these are transport limits, not business deadlines.
type HTTPOptions struct {
	// ReadHeaderTimeout limits header reads. Zero falls back to ReadTimeout;
	// a negative value disables the header deadline.
	ReadHeaderTimeout time.Duration
	// ReadTimeout limits reading the entire request, including its body.
	// Zero or a negative value disables this timeout.
	ReadTimeout time.Duration
	// WriteTimeout limits response writes, not handler execution.
	// Zero or a negative value disables this timeout.
	WriteTimeout time.Duration
	// IdleTimeout limits keep-alive waits. Zero falls back to ReadTimeout;
	// a negative value disables the idle deadline.
	IdleTimeout time.Duration
	// MaxHeaderBytes limits request-line and header parsing, not the body.
	// Zero uses net/http.DefaultMaxHeaderBytes. Negative values are invalid.
	MaxHeaderBytes int
}

// DefaultHTTPOptions preserves the framework's existing transport defaults.
func DefaultHTTPOptions() HTTPOptions {
	return HTTPOptions{ReadHeaderTimeout: 5 * time.Second}
}

// Validate checks configuration without starting resources or a listener.
func (o HTTPOptions) Validate() error {
	if o.MaxHeaderBytes < 0 {
		return errors.New("nestix: MaxHeaderBytes must not be negative")
	}
	return nil
}
