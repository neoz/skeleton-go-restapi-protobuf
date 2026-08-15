package store

import "sync"

// Sessions anh xa token phien sang id user. Khong co han su dung: day la skeleton
// minh hoa duong di cua cookie, khong phai mo hinh phien day du.
type Sessions struct {
	mu      sync.RWMutex
	byToken map[string]string
}

func NewSessions() *Sessions {
	return &Sessions{byToken: make(map[string]string)}
}

func (s *Sessions) Create(token, userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.byToken[token] = userID
}

func (s *Sessions) UserID(token string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	id, ok := s.byToken[token]
	if !ok {
		return "", ErrNotFound
	}
	return id, nil
}
