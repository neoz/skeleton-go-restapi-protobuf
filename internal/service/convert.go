package service

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	userv1 "go-restapi-protobuf/gen/user/v1"
	"go-restapi-protobuf/internal/store"
)

func toProto(u store.User) *userv1.User {
	return &userv1.User{
		Id:          u.ID,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		CreatedAt:   timestamppb.New(u.CreatedAt),
		UpdatedAt:   timestamppb.New(u.UpdatedAt),
	}
}
