package store

import (
	"errors"
	"sync"
	"testing"
)

func TestSessionCreateThenUserID(t *testing.T) {
	s := NewSessions()
	s.Create("token-abc", "u1")

	got, err := s.UserID("token-abc")
	if err != nil {
		t.Fatalf("UserID loi: %v", err)
	}
	if got != "u1" {
		t.Errorf("UserID = %q, mong doi u1", got)
	}
}

func TestSessionUnknownTokenReturnsErrNotFound(t *testing.T) {
	s := NewSessions()

	if _, err := s.UserID("khong-ton-tai"); !errors.Is(err, ErrNotFound) {
		t.Errorf("UserID tra ve %v, mong doi ErrNotFound", err)
	}
}

// Token phan biet hoa thuong, khac voi email.
func TestSessionTokenIsCaseSensitive(t *testing.T) {
	s := NewSessions()
	s.Create("Token-ABC", "u1")

	if _, err := s.UserID("token-abc"); !errors.Is(err, ErrNotFound) {
		t.Errorf("UserID tra ve %v, mong doi ErrNotFound", err)
	}
}

func TestSessionConcurrentAccessIsSafe(t *testing.T) {
	s := NewSessions()

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			token := string(rune('a' + i%26))
			s.Create(token, "u1")
			_, _ = s.UserID(token)
		}(i)
	}
	wg.Wait()
}
