package runtime

import (
	"context"
	"errors"
	"net/http"
)

var (
	ErrNotInitialized = errors.New("nestix: application is not initialized")
	ErrClosed         = errors.New("nestix: application is closed")
)

// Init runs constructors, validates the handler and starts resources once,
// without listening. The first caller owns startup cancellation. Other callers
// can cancel their own wait without restarting or cancelling that attempt.
func (s *Server) Init(ctx context.Context) error {
	s.mu.Lock()
	if s.stopDone != nil {
		s.mu.Unlock()
		return ErrClosed
	}
	if done := s.initDone; done != nil {
		s.mu.Unlock()
		if err := waitFor(ctx, done); err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.stopDone != nil {
			return errors.Join(ErrClosed, s.initErr)
		}
		return s.initErr
	}
	if err := ctx.Err(); err != nil {
		s.mu.Unlock()
		return err
	}
	s.initDone = make(chan struct{})
	start, cancel := context.WithCancel(ctx)
	s.initCancel = cancel
	s.mu.Unlock()

	err := s.initialize(start)
	cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.started = err == nil
	if s.stopDone != nil {
		err = errors.Join(ErrClosed, err)
	}
	s.initErr = err
	s.initCancel = nil
	close(s.initDone)
	return err
}

// Handler is available only after successful initialization and before Close.
// The caller must finish direct requests or shut down its external server
// before closing the application. Previously returned handlers are not revoked.
func (s *Server) Handler() (http.Handler, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopDone != nil {
		return nil, ErrClosed
	}
	if s.initDone == nil {
		return nil, ErrNotInitialized
	}
	select {
	case <-s.initDone:
		if s.initErr != nil {
			return nil, s.initErr
		}
		return s.http.Handler, nil
	default:
		return nil, ErrNotInitialized
	}
}

// Close starts one shutdown attempt and waits for it. ctx limits this caller's
// wait; cleanup continues under the application's stop budget if it leaves.
// Constructors and lifecycle hooks must not synchronously close their own app.
func (s *Server) Close(ctx context.Context) error {
	if ctx.Value(startHookKey{}) == s || ctx.Value(stopHookKey{}) == s {
		return errors.New("nestix: cannot synchronously close from a lifecycle hook")
	}
	s.mu.Lock()
	if s.stopDone == nil {
		s.stopDone = s.closed
		if s.initDone == nil {
			close(s.closed)
		} else {
			if s.initCancel != nil {
				s.initCancel()
			}
			if s.listenCancel != nil {
				s.listenCancel()
			}
			go s.stop(context.WithoutCancel(ctx))
		}
	}
	done := s.stopDone
	s.mu.Unlock()
	if err := waitFor(ctx, done); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopErr
}

func (s *Server) stop(base context.Context) {
	<-s.initDone
	s.mu.Lock()
	listenDone := s.listenDone
	s.mu.Unlock()
	if listenDone != nil {
		<-listenDone
	}

	// Publication through initDone/listenDone precedes all resource reads.
	var err error
	if s.started {
		ctx, cancel := context.WithTimeout(base, s.app.StopTimeout())
		err = s.shutdown(ctx)
		if s.serving {
			<-s.served
		}
		err = errors.Join(err, s.app.Stop(ctx))
		cancel()
	}
	s.dev.Close()
	s.mu.Lock()
	s.stopErr = err
	close(s.closed)
	s.mu.Unlock()
}

func waitFor(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-done:
		return nil
	default:
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
