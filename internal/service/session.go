package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	userv1 "go-restapi-protobuf/gen/user/v1"
	"go-restapi-protobuf/internal/httpmeta"
)

const sessionCookieName = "sid"

// GetUserByEmail tra 301 ve URL canonical thay vi tra body user, de client ghi nho
// dia chi that cua resource.
func (s *UserService) GetUserByEmail(ctx context.Context, req *userv1.GetUserByEmailRequest) (*emptypb.Empty, error) {
	if err := validateEmail(req.GetEmail()); err != nil {
		return nil, err
	}

	u, err := s.store.GetByEmail(req.GetEmail())
	if err != nil {
		return nil, toStatusError(err)
	}

	if err := httpmeta.Redirect(ctx, http.StatusMovedPermanently, "/v1/users/"+u.ID); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

// CreateSession luu phien, dat cookie roi redirect 302 ve trang user.
//
// CANH BAO: KHONG co xac thuc credential. Bat ky ai biet email cua nguoi khac deu
// lay duoc phien cua ho. Day la minh hoa duong di cua Set-Cookie va vong doi cookie,
// KHONG phai mo hinh dang nhap - dung sao chep nguyen vao he thong that.
//
// Muon thanh dang nhap that thi can: them PasswordHash vao store.User, them field
// password vao CreateSessionRequest, so bang bcrypt/argon2 truoc khi tao phien, va
// tra cung mot loi Unauthenticated cho ca email sai lan mat khau sai de khong lo
// email nao dang ton tai.
func (s *UserService) CreateSession(ctx context.Context, req *userv1.CreateSessionRequest) (*emptypb.Empty, error) {
	if err := validateEmail(req.GetEmail()); err != nil {
		return nil, err
	}

	u, err := s.store.GetByEmail(req.GetEmail())
	if err != nil {
		return nil, toStatusError(err)
	}

	token := s.newToken()
	s.sessions.Create(token, u.ID)

	// Secure khong bat vi server nay chay HTTP thuan tren localhost - bat len thi
	// browser khong bao gio gui lai cookie. Chay that sau TLS thi PHAI them
	// Secure: true.
	cookie := &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
	if err := httpmeta.SetCookie(ctx, cookie); err != nil {
		return nil, err
	}
	if err := httpmeta.Redirect(ctx, http.StatusFound, "/v1/users/"+u.ID); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

// GetCurrentUser tra user cua phien hien tai.
//
// Day la vi du cho quy tac "authorization dat o service, khong dat o interceptor":
// gateway chay in-process nen interceptor gRPC khong thay request REST, con ham nay
// thi ca hai giao thuc deu phai di qua.
func (s *UserService) GetCurrentUser(ctx context.Context, _ *userv1.GetCurrentUserRequest) (*userv1.User, error) {
	token, ok := sessionToken(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "session cookie is required")
	}

	userID, err := s.sessions.UserID(token)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "session is invalid or expired")
	}

	u, err := s.store.Get(userID)
	if err != nil {
		return nil, toStatusError(err)
	}
	return toProto(u), nil
}

// sessionToken lay token tu cookie (duong REST) hoac tu header authorization
// (duong gRPC thuan, noi khong co khai niem cookie).
func sessionToken(ctx context.Context) (string, bool) {
	if token, ok := httpmeta.Cookie(ctx, sessionCookieName); ok {
		return token, true
	}

	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", false
	}
	for _, v := range md.Get("authorization") {
		if token, found := strings.CutPrefix(v, "Bearer "); found && token != "" {
			return token, true
		}
	}
	return "", false
}

// newSessionToken sinh token 256 bit tu crypto/rand. uuid khong dung o day: token
// phien la bi mat, khong phai dinh danh.
func newSessionToken() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand khong doc duoc: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}
