// Package service chua toan bo business logic.
//
// Gateway chay in-process nen gRPC interceptor KHONG thay request den tu REST.
// Vi vay moi validation va authorization phai dat o day, khong dat o interceptor.
package service

import (
	"context"
	"errors"
	"net/mail"
	"strconv"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	userv1 "go-restapi-protobuf/gen/user/v1"
	"go-restapi-protobuf/internal/store"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

type UserService struct {
	userv1.UnimplementedUserServiceServer

	store *store.Memory
	// sessions la chi tiet noi bo: khong ai ngoai service can toi no.
	sessions *store.Sessions
	now      func() time.Time
	newID    func() string
	newToken func() string
}

func NewUserService(st *store.Memory) *UserService {
	return &UserService{
		store:    st,
		sessions: store.NewSessions(),
		now:      func() time.Time { return time.Now().UTC() },
		newID:    uuid.NewString,
		newToken: newSessionToken,
	}
}

func (s *UserService) CreateUser(ctx context.Context, req *userv1.CreateUserRequest) (*userv1.User, error) {
	in := req.GetUser()
	if in == nil {
		return nil, status.Error(codes.InvalidArgument, "user is required")
	}
	if err := validateEmail(in.GetEmail()); err != nil {
		return nil, err
	}

	now := s.now()
	created, err := s.store.Create(store.User{
		ID:          s.newID(),
		Email:       in.GetEmail(),
		DisplayName: in.GetDisplayName(),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return nil, toStatusError(err)
	}

	return toProto(created), nil
}

func (s *UserService) GetUser(ctx context.Context, req *userv1.GetUserRequest) (*userv1.User, error) {
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	found, err := s.store.Get(req.GetId())
	if err != nil {
		return nil, toStatusError(err)
	}

	return toProto(found), nil
}

func (s *UserService) ListUsers(ctx context.Context, req *userv1.ListUsersRequest) (*userv1.ListUsersResponse, error) {
	size := int(req.GetPageSize())
	switch {
	case size <= 0:
		size = defaultPageSize
	case size > maxPageSize:
		size = maxPageSize
	}

	offset := 0
	if token := req.GetPageToken(); token != "" {
		parsed, err := strconv.Atoi(token)
		if err != nil || parsed < 0 {
			return nil, status.Errorf(codes.InvalidArgument, "invalid page_token: %q", token)
		}
		offset = parsed
	}

	items, total := s.store.List(req.GetFilter(), offset, size)

	resp := &userv1.ListUsersResponse{Users: make([]*userv1.User, 0, len(items))}
	for _, u := range items {
		resp.Users = append(resp.Users, toProto(u))
	}
	if offset+len(items) < total {
		resp.NextPageToken = strconv.Itoa(offset + len(items))
	}

	return resp, nil
}

func (s *UserService) UpdateUser(ctx context.Context, req *userv1.UpdateUserRequest) (*userv1.User, error) {
	in := req.GetUser()
	if in.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user.id is required")
	}

	existing, err := s.store.Get(in.GetId())
	if err != nil {
		return nil, toStatusError(err)
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"email", "display_name"}
	}
	for _, path := range paths {
		switch path {
		case "email":
			if err := validateEmail(in.GetEmail()); err != nil {
				return nil, err
			}
			existing.Email = in.GetEmail()
		case "display_name":
			existing.DisplayName = in.GetDisplayName()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "invalid update_mask path: %q", path)
		}
	}
	existing.UpdatedAt = s.now()

	updated, err := s.store.Update(existing)
	if err != nil {
		return nil, toStatusError(err)
	}

	return toProto(updated), nil
}

func (s *UserService) DeleteUser(ctx context.Context, req *userv1.DeleteUserRequest) (*emptypb.Empty, error) {
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	if err := s.store.Delete(req.GetId()); err != nil {
		return nil, toStatusError(err)
	}

	return &emptypb.Empty{}, nil
}

func validateEmail(email string) error {
	if email == "" {
		return status.Error(codes.InvalidArgument, "email is required")
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return status.Errorf(codes.InvalidArgument, "email is not a valid address: %q", email)
	}
	return nil
}

func toStatusError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return status.Error(codes.NotFound, "user not found")
	case errors.Is(err, store.ErrEmailExists):
		return status.Error(codes.AlreadyExists, "email already exists")
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
