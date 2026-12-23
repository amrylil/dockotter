package uploads

import "sync"

// session is a chunked upload that is not complete yet. Sessions do not survive a restart.
type session struct {
	projectID   int64
	ext         string
	totalSize   int64 // 0 if unknown
	totalChunks int
	dir         string

	mu       sync.Mutex
	received map[int]bool
}

// markReceived records a chunk and returns how many there are.
func (s *session) markReceived(index int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.received[index] = true
	return len(s.received)
}

func (s *session) missing() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	var missing []int
	for i := range s.totalChunks {
		if !s.received[i] {
			missing = append(missing, i)
		}
	}
	return missing
}

type sessionStore struct {
	mu   sync.Mutex
	byID map[string]*session
}

func newSessionStore() *sessionStore {
	return &sessionStore{byID: make(map[string]*session)}
}

func (st *sessionStore) put(id string, s *session) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.byID[id] = s
}

func (st *sessionStore) get(id string) (*session, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.byID[id]
	return s, ok
}

func (st *sessionStore) delete(id string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.byID, id)
}
