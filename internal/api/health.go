package api

import (
	"net/http"

	"github.com/muskec06/peergate/internal/health"
	"github.com/muskec06/peergate/internal/store"
)

const (
	maxOpen   = 1000
	maxClosed = 50
)

// health answers with what is wrong now and what was lately.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	open, err := s.store.Problems(r.Context(), true, maxOpen)
	if err != nil {
		s.broken(w, r, err)
		return
	}
	closed, err := s.store.Problems(r.Context(), false, maxClosed)
	if err != nil {
		s.broken(w, r, err)
		return
	}
	// As in the report of failover. Why NetBird cannot be read is no secret.
	if u := r.Context().Value(userKey{}).(store.User); u.Role != store.Operator {
		for _, list := range [][]health.Problem{open, closed} {
			for i := range list {
				if list[i].Code != health.NetBirdProblem {
					list[i].Detail = ""
				}
			}
		}
	}
	s.reply(w, http.StatusOK, map[string][]health.Problem{"open": open, "closed": closed})
}
