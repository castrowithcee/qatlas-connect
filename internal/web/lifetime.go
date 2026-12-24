package web

import (
	"context"
	"net/http"
	"time"
)

// Limits of a connection to this server. There is no write limit: a connection test and a consent take longer
// than any page. The read limits are variables only so a test can shorten them.
var (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
)

const idleTimeout = 2 * time.Minute

// saveWait bounds how long stopping waits for a save in flight. A variable only so a test can shorten it.
var saveWait = 30 * time.Second

// finishSave waits until no save is in flight, at most saveWait, so stopping never falls between a stored
// secret and its configuration. It keeps writeMu, so no save starts afterwards.
func (s *Server) finishSave() {
	if s.writeMu.TryLock() {
		return
	}
	idle := make(chan struct{})
	go func() {
		s.writeMu.Lock()
		close(idle)
	}()
	select {
	case <-idle:
		// The page that answers the save may still be on its way.
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = s.http.Shutdown(ctx)
	case <-time.After(saveWait):
	}
}

// withoutReadDeadline lifts the read limit from a request that has no body left to read. It would otherwise
// cancel the request while its handler still works.
func withoutReadDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body == nil || r.Body == http.NoBody {
			liftReadDeadline(w)
		}
		next.ServeHTTP(w, r)
	})
}

// liftReadDeadline has no effect on a writer without a connection, as in a test.
func liftReadDeadline(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
}
