package api

import (
	"net/http"

	"github.com/muskec06/peergate/internal/relay"
	"github.com/muskec06/peergate/internal/store"
)

// relayTraffic answers how much goes over the relay of this server.
func (s *Server) relayTraffic(w http.ResponseWriter, r *http.Request) {
	months, err := s.store.RelayMonths(r.Context(), 13)
	if err != nil {
		s.broken(w, r, err)
		return
	}
	out := struct {
		Configured bool          `json:"configured"`
		State      *relay.State  `json:"state"` // null until the first look
		Months     []relay.Month `json:"months"`
	}{Configured: s.relay != nil, Months: months}
	if s.relay != nil {
		out.State = s.relay.Current()
		if u := r.Context().Value(userKey{}).(store.User); out.State != nil && out.State.Error != "" && u.Role != store.Operator {
			state := *out.State
			state.Error = "unreachable"
			out.State = &state
		}
	}
	s.reply(w, http.StatusOK, out)
}
