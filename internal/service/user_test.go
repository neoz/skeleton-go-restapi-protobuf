package service

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	userv1 "go-restapi-protobuf/gen/user/v1"
	"go-restapi-protobuf/internal/store"
)

// newTestService tra ve service voi dong ho va bo sinh id tat dinh, de assert chinh xac.
func newTestService() *UserService {
	s := NewUserService(store.NewMemory())

	fixed := time.Unix(1700000000, 0).UTC()
	s.now = func() time.Time { return fixed }

	counter := 0
	s.newID = func() string {
		counter++
		return "id-" + string(rune('0'+counter))
	}
	return s
}

func mustCreate(t *testing.T, s *UserService, email, name string) *userv1.User {
	t.Helper()

	u, err := s.CreateUser(context.Background(), &userv1.CreateUserRequest{
		User: &userv1.User{Email: email, DisplayName: name},
	})
	if err != nil {
		t.Fatalf("CreateUser(%q) loi: %v", email, err)
	}
	return u
}

func assertCode(t *testing.T, err error, want codes.Code) {
	t.Helper()

	if got := status.Code(err); got != want {
		t.Errorf("code = %v (err %v), mong doi %v", got, err, want)
	}
}

func TestCreateUserAssignsIDAndTimestamps(t *testing.T) {
	s := newTestService()

	got := mustCreate(t, s, "alice@example.com", "Alice")

	if got.GetId() != "id-1" {
		t.Errorf("id = %q, mong doi id-1", got.GetId())
	}
	if got.GetCreatedAt() == nil || got.GetUpdatedAt() == nil {
		t.Errorf("created_at/updated_at khong duoc rong: %+v", got)
	}
	if got.GetCreatedAt().AsTime() != time.Unix(1700000000, 0).UTC() {
		t.Errorf("created_at = %v, mong doi dong ho tat dinh", got.GetCreatedAt().AsTime())
	}
}

func TestCreateUserRejectsMissingAndInvalidEmail(t *testing.T) {
	s := newTestService()
	ctx := context.Background()

	_, err := s.CreateUser(ctx, &userv1.CreateUserRequest{User: &userv1.User{DisplayName: "No Email"}})
	assertCode(t, err, codes.InvalidArgument)

	_, err = s.CreateUser(ctx, &userv1.CreateUserRequest{User: &userv1.User{Email: "khong-phai-email"}})
	assertCode(t, err, codes.InvalidArgument)

	_, err = s.CreateUser(ctx, &userv1.CreateUserRequest{})
	assertCode(t, err, codes.InvalidArgument)
}

func TestCreateUserRejectsDuplicateEmail(t *testing.T) {
	s := newTestService()
	mustCreate(t, s, "alice@example.com", "Alice")

	_, err := s.CreateUser(context.Background(), &userv1.CreateUserRequest{
		User: &userv1.User{Email: "alice@example.com", DisplayName: "Alice 2"},
	})

	assertCode(t, err, codes.AlreadyExists)
}

func TestGetUserMissingReturnsNotFound(t *testing.T) {
	s := newTestService()

	_, err := s.GetUser(context.Background(), &userv1.GetUserRequest{Id: "khong-ton-tai"})

	assertCode(t, err, codes.NotFound)
}

func TestListUsersAppliesFilterAndPaging(t *testing.T) {
	s := newTestService()
	mustCreate(t, s, "alice@example.com", "Alice")
	mustCreate(t, s, "bob@example.com", "Bob")
	mustCreate(t, s, "carol@example.com", "Carol")

	page1, err := s.ListUsers(context.Background(), &userv1.ListUsersRequest{PageSize: 2})
	if err != nil {
		t.Fatalf("ListUsers loi: %v", err)
	}
	if len(page1.GetUsers()) != 2 {
		t.Fatalf("trang 1 co %d user, mong doi 2", len(page1.GetUsers()))
	}
	if page1.GetNextPageToken() != "2" {
		t.Errorf("next_page_token = %q, mong doi \"2\"", page1.GetNextPageToken())
	}

	page2, err := s.ListUsers(context.Background(), &userv1.ListUsersRequest{
		PageSize:  2,
		PageToken: page1.GetNextPageToken(),
	})
	if err != nil {
		t.Fatalf("ListUsers trang 2 loi: %v", err)
	}
	if len(page2.GetUsers()) != 1 {
		t.Errorf("trang 2 co %d user, mong doi 1", len(page2.GetUsers()))
	}
	if page2.GetNextPageToken() != "" {
		t.Errorf("next_page_token trang cuoi = %q, mong doi rong", page2.GetNextPageToken())
	}

	filtered, err := s.ListUsers(context.Background(), &userv1.ListUsersRequest{Filter: "bob"})
	if err != nil {
		t.Fatalf("ListUsers co filter loi: %v", err)
	}
	if len(filtered.GetUsers()) != 1 || filtered.GetUsers()[0].GetEmail() != "bob@example.com" {
		t.Errorf("filter tra ve %+v, mong doi mot user bob@example.com", filtered.GetUsers())
	}
}

func TestListUsersRejectsBadPageToken(t *testing.T) {
	s := newTestService()

	_, err := s.ListUsers(context.Background(), &userv1.ListUsersRequest{PageToken: "khong-phai-so"})

	assertCode(t, err, codes.InvalidArgument)
}

func TestUpdateUserWithMaskChangesOnlyListedFields(t *testing.T) {
	s := newTestService()
	created := mustCreate(t, s, "alice@example.com", "Alice")

	got, err := s.UpdateUser(context.Background(), &userv1.UpdateUserRequest{
		User:       &userv1.User{Id: created.GetId(), Email: "bo-qua@example.com", DisplayName: "Alice Moi"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
	})
	if err != nil {
		t.Fatalf("UpdateUser loi: %v", err)
	}

	if got.GetDisplayName() != "Alice Moi" {
		t.Errorf("display_name = %q, mong doi %q", got.GetDisplayName(), "Alice Moi")
	}
	if got.GetEmail() != "alice@example.com" {
		t.Errorf("email = %q, mask khong chua email nen phai giu nguyen", got.GetEmail())
	}
}

func TestUpdateUserWithEmptyMaskUpdatesAllMutableFields(t *testing.T) {
	s := newTestService()
	created := mustCreate(t, s, "alice@example.com", "Alice")

	got, err := s.UpdateUser(context.Background(), &userv1.UpdateUserRequest{
		User: &userv1.User{Id: created.GetId(), Email: "alice2@example.com", DisplayName: "Alice Moi"},
	})
	if err != nil {
		t.Fatalf("UpdateUser loi: %v", err)
	}

	if got.GetEmail() != "alice2@example.com" || got.GetDisplayName() != "Alice Moi" {
		t.Errorf("mask rong phai cap nhat ca hai field, nhan duoc %+v", got)
	}
}

func TestUpdateUserRejectsUnknownMaskPath(t *testing.T) {
	s := newTestService()
	created := mustCreate(t, s, "alice@example.com", "Alice")

	_, err := s.UpdateUser(context.Background(), &userv1.UpdateUserRequest{
		User:       &userv1.User{Id: created.GetId()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"created_at"}},
	})

	assertCode(t, err, codes.InvalidArgument)
}

func TestUpdateUserMissingIDReturnsInvalidArgument(t *testing.T) {
	s := newTestService()

	_, err := s.UpdateUser(context.Background(), &userv1.UpdateUserRequest{User: &userv1.User{}})

	assertCode(t, err, codes.InvalidArgument)
}

func TestUpdateUserMissingUserReturnsNotFound(t *testing.T) {
	s := newTestService()

	_, err := s.UpdateUser(context.Background(), &userv1.UpdateUserRequest{
		User: &userv1.User{Id: "khong-ton-tai", DisplayName: "X"},
	})

	assertCode(t, err, codes.NotFound)
}

func TestDeleteUser(t *testing.T) {
	s := newTestService()
	created := mustCreate(t, s, "alice@example.com", "Alice")
	ctx := context.Background()

	if _, err := s.DeleteUser(ctx, &userv1.DeleteUserRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("DeleteUser loi: %v", err)
	}

	_, err := s.GetUser(ctx, &userv1.GetUserRequest{Id: created.GetId()})
	assertCode(t, err, codes.NotFound)

	_, err = s.DeleteUser(ctx, &userv1.DeleteUserRequest{Id: created.GetId()})
	assertCode(t, err, codes.NotFound)
}
