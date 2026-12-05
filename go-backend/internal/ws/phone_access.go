package ws

import "time"

// PhoneAccessSession (plan 396 手机本地): a connected agent that takes
// SetPhoneAccess. Started identifies the session (a reconnect = a new one, so
// the module sends its full state again); On = the agent said at connect that
// its phone-access listener runs (pa=1).
type PhoneAccessSession struct {
	Version int
	On      bool
	Started time.Time
}

// PhoneAccessNodes lists the connected phone-access capable nodes.
func (s *Server) PhoneAccessNodes() map[int64]PhoneAccessSession {
	out := map[int64]PhoneAccessSession{}
	if s == nil {
		return out
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for id, ns := range s.nodes {
		if ns != nil && ns.phoneAccess > 0 {
			out[id] = PhoneAccessSession{Version: ns.phoneAccess, On: ns.phoneAccessOn, Started: ns.startedAt}
		}
	}
	return out
}
