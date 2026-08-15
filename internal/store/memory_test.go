package store

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func seed(t *testing.T, m *Memory, id, email, name string, createdAt time.Time) User {
	t.Helper()

	u, err := m.Create(User{
		ID:          id,
		Email:       email,
		DisplayName: name,
		CreatedAt:   createdAt,
		UpdatedAt:   createdAt,
	})
	if err != nil {
		t.Fatalf("Create(%q) loi: %v", id, err)
	}
	return u
}

func TestCreateThenGet(t *testing.T) {
	m := NewMemory()
	now := time.Unix(1000, 0).UTC()

	seed(t, m, "u1", "a@example.com", "Alice", now)

	got, err := m.Get("u1")
	if err != nil {
		t.Fatalf("Get loi: %v", err)
	}
	if got.Email != "a@example.com" || got.DisplayName != "Alice" {
		t.Errorf("Get tra ve %+v, mong doi email a@example.com va ten Alice", got)
	}
}

func TestGetMissingReturnsErrNotFound(t *testing.T) {
	m := NewMemory()

	if _, err := m.Get("khong-ton-tai"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get tra ve %v, mong doi ErrNotFound", err)
	}
}

func TestGetByEmailIsCaseInsensitive(t *testing.T) {
	m := NewMemory()
	now := time.Unix(1000, 0).UTC()
	seed(t, m, "u1", "a@example.com", "Alice", now)

	got, err := m.GetByEmail("A@Example.COM")
	if err != nil {
		t.Fatalf("GetByEmail loi: %v", err)
	}
	if got.ID != "u1" {
		t.Errorf("GetByEmail tra ve id %q, mong doi u1", got.ID)
	}
}

func TestGetByEmailMissingReturnsErrNotFound(t *testing.T) {
	m := NewMemory()

	if _, err := m.GetByEmail("khong-ai@example.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetByEmail tra ve %v, mong doi ErrNotFound", err)
	}
}

func TestCreateDuplicateEmailReturnsErrEmailExists(t *testing.T) {
	m := NewMemory()
	now := time.Unix(1000, 0).UTC()
	seed(t, m, "u1", "a@example.com", "Alice", now)

	_, err := m.Create(User{ID: "u2", Email: "A@EXAMPLE.COM", CreatedAt: now})

	if !errors.Is(err, ErrEmailExists) {
		t.Errorf("Create email trung hoa thuong tra ve %v, mong doi ErrEmailExists", err)
	}
}

func TestUpdateMissingReturnsErrNotFound(t *testing.T) {
	m := NewMemory()

	if _, err := m.Update(User{ID: "u1", Email: "a@example.com"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("Update tra ve %v, mong doi ErrNotFound", err)
	}
}

func TestUpdateToEmailOfAnotherUserReturnsErrEmailExists(t *testing.T) {
	m := NewMemory()
	now := time.Unix(1000, 0).UTC()
	seed(t, m, "u1", "a@example.com", "Alice", now)
	seed(t, m, "u2", "b@example.com", "Bob", now)

	_, err := m.Update(User{ID: "u2", Email: "a@example.com", CreatedAt: now})

	if !errors.Is(err, ErrEmailExists) {
		t.Errorf("Update tra ve %v, mong doi ErrEmailExists", err)
	}
}

func TestUpdateKeepingOwnEmailSucceeds(t *testing.T) {
	m := NewMemory()
	now := time.Unix(1000, 0).UTC()
	seed(t, m, "u1", "a@example.com", "Alice", now)

	got, err := m.Update(User{ID: "u1", Email: "a@example.com", DisplayName: "Alice Moi", CreatedAt: now})
	if err != nil {
		t.Fatalf("Update loi: %v", err)
	}
	if got.DisplayName != "Alice Moi" {
		t.Errorf("DisplayName = %q, mong doi %q", got.DisplayName, "Alice Moi")
	}
}

func TestDeleteRemovesUser(t *testing.T) {
	m := NewMemory()
	seed(t, m, "u1", "a@example.com", "Alice", time.Unix(1000, 0).UTC())

	if err := m.Delete("u1"); err != nil {
		t.Fatalf("Delete loi: %v", err)
	}
	if _, err := m.Get("u1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("sau Delete, Get tra ve %v, mong doi ErrNotFound", err)
	}
	if err := m.Delete("u1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete lan hai tra ve %v, mong doi ErrNotFound", err)
	}
}

func TestListSortsByCreatedAtThenID(t *testing.T) {
	m := NewMemory()
	base := time.Unix(1000, 0).UTC()
	seed(t, m, "u3", "c@example.com", "Carol", base.Add(2*time.Second))
	seed(t, m, "u1", "a@example.com", "Alice", base)
	seed(t, m, "u2", "b@example.com", "Bob", base.Add(time.Second))

	items, total := m.List("", 0, 10)

	if total != 3 {
		t.Fatalf("total = %d, mong doi 3", total)
	}
	wantOrder := []string{"u1", "u2", "u3"}
	for i, want := range wantOrder {
		if items[i].ID != want {
			t.Errorf("items[%d].ID = %q, mong doi %q", i, items[i].ID, want)
		}
	}
}

func TestListFilterMatchesEmailAndDisplayNameCaseInsensitively(t *testing.T) {
	m := NewMemory()
	base := time.Unix(1000, 0).UTC()
	seed(t, m, "u1", "alice@example.com", "Alice", base)
	seed(t, m, "u2", "bob@example.com", "Bobby", base.Add(time.Second))

	byEmail, total := m.List("ALICE@", 0, 10)
	if total != 1 || byEmail[0].ID != "u1" {
		t.Errorf("loc theo email: total=%d items=%+v, mong doi 1 ket qua u1", total, byEmail)
	}

	byName, total := m.List("bobb", 0, 10)
	if total != 1 || byName[0].ID != "u2" {
		t.Errorf("loc theo display_name: total=%d items=%+v, mong doi 1 ket qua u2", total, byName)
	}
}

func TestListPaginates(t *testing.T) {
	m := NewMemory()
	base := time.Unix(1000, 0).UTC()
	seed(t, m, "u1", "a@example.com", "A", base)
	seed(t, m, "u2", "b@example.com", "B", base.Add(time.Second))
	seed(t, m, "u3", "c@example.com", "C", base.Add(2*time.Second))

	page1, total := m.List("", 0, 2)
	if total != 3 || len(page1) != 2 || page1[0].ID != "u1" || page1[1].ID != "u2" {
		t.Fatalf("trang 1 = %+v (total %d), mong doi u1 va u2", page1, total)
	}

	page2, total := m.List("", 2, 2)
	if total != 3 || len(page2) != 1 || page2[0].ID != "u3" {
		t.Fatalf("trang 2 = %+v (total %d), mong doi u3", page2, total)
	}

	beyond, total := m.List("", 99, 2)
	if total != 3 || len(beyond) != 0 {
		t.Errorf("offset vuot qua = %+v (total %d), mong doi rong", beyond, total)
	}
}

func TestConcurrentAccessIsSafe(t *testing.T) {
	m := NewMemory()
	now := time.Unix(1000, 0).UTC()

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			id := "u" + string(rune('a'+i%26)) + string(rune('a'+i/26))
			_, _ = m.Create(User{ID: id, Email: id + "@example.com", CreatedAt: now})
			_, _ = m.Get(id)
			_, _ = m.List("", 0, 10)
		}(i)
	}
	wg.Wait()
}
