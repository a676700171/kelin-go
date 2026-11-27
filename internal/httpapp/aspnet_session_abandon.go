package httpapp

// Abandon invalidates this state instance, not a later state that reuses the
// same valid cookie ID. Callers already hold the request lock.
func (s *ASPNETSession) Abandon() bool {
	if s == nil || s.store == nil || s.entry == nil {
		return false
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	entry := s.store.entries[s.id]
	if entry != s.entry {
		return false
	}
	delete(s.store.entries, s.id)
	clear(entry.values)
	entry.adminMenu = nil
	return true
}
