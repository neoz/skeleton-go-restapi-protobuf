// Package store cung cap luu tru in-memory cho user.
// Package nay khong biet gi ve protobuf hay gRPC.
package store

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound    = errors.New("store: user not found")
	ErrEmailExists = errors.New("store: email already exists")
)

type User struct {
	ID          string
	Email       string
	DisplayName string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Memory struct {
	mu    sync.RWMutex
	users map[string]User
}

func NewMemory() *Memory {
	return &Memory{users: make(map[string]User)}
}

func (m *Memory) Create(u User) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.users {
		if strings.EqualFold(existing.Email, u.Email) {
			return User{}, ErrEmailExists
		}
	}

	m.users[u.ID] = u
	return u, nil
}

func (m *Memory) Get(id string) (User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	u, ok := m.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

// GetByEmail tra ve user theo email, khong phan biet hoa thuong. Email la duy nhat
// nen ket qua khong nhap nhang.
func (m *Memory) GetByEmail(email string) (User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, u := range m.users {
		if strings.EqualFold(u.Email, email) {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

func (m *Memory) Update(u User) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.users[u.ID]; !ok {
		return User{}, ErrNotFound
	}
	for id, existing := range m.users {
		if id != u.ID && strings.EqualFold(existing.Email, u.Email) {
			return User{}, ErrEmailExists
		}
	}

	m.users[u.ID] = u
	return u, nil
}

func (m *Memory) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.users[id]; !ok {
		return ErrNotFound
	}

	delete(m.users, id)
	return nil
}

// List tra ve cac user khop filter, sap xep theo CreatedAt roi ID, cat theo offset/limit.
// total la tong so user khop filter truoc khi cat, dung de tinh next_page_token.
func (m *Memory) List(filter string, offset, limit int) ([]User, int) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	needle := strings.ToLower(filter)
	matched := make([]User, 0, len(m.users))
	for _, u := range m.users {
		if needle == "" ||
			strings.Contains(strings.ToLower(u.Email), needle) ||
			strings.Contains(strings.ToLower(u.DisplayName), needle) {
			matched = append(matched, u)
		}
	}

	sort.Slice(matched, func(i, j int) bool {
		if matched[i].CreatedAt.Equal(matched[j].CreatedAt) {
			return matched[i].ID < matched[j].ID
		}
		return matched[i].CreatedAt.Before(matched[j].CreatedAt)
	})

	total := len(matched)
	if offset >= total {
		return nil, total
	}

	end := offset + limit
	if end > total {
		end = total
	}
	return matched[offset:end], total
}
