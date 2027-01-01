package runtime

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

// prepareHTTPShutdown lets net/http drain owned connections before resources
// stop. External servers and direct Handler calls remain caller-owned.
func prepareHTTPShutdown(s *http.Server) func(context.Context) error {
	base, cancel := context.WithCancel(context.Background())
	s.BaseContext = func(net.Listener) context.Context { return base }
	return func(ctx context.Context) error {
		defer cancel()
		drain := ctx
		if deadline, ok := ctx.Deadline(); ok {
			// Leave part of the stop budget for resource hooks after a forced close.
			reserve := min(max(time.Until(deadline), 0)/5, time.Second)
			var finish context.CancelFunc
			drain, finish = context.WithDeadline(ctx, deadline.Add(-reserve))
			defer finish()
		}
		err := s.Shutdown(drain)
		if err != nil {
			cancel()
			return errors.Join(err, s.Close())
		}
		return nil
	}
}
