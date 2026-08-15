package service

import (
	"context"
	"strconv"
	"testing"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	userv1 "go-restapi-protobuf/gen/user/v1"
	"go-restapi-protobuf/internal/store"
)

// newStreamContext mo phong ctx ma grpc-gateway va grpc.Server deu cung cap:
// co ServerTransportStream nen service ghi duoc header qua grpc.SetHeader.
func newStreamContext() (context.Context, *runtime.ServerTransportStream) {
	stream := &runtime.ServerTransportStream{}
	return grpc.NewContextWithServerTransportStream(context.Background(), stream), stream
}

func seedUser(t *testing.T, s *UserService, email string) *userv1.User {
	t.Helper()

	u, err := s.CreateUser(context.Background(), &userv1.CreateUserRequest{
		User: &userv1.User{Email: email, DisplayName: "Test"},
	})
	if err != nil {
		t.Fatalf("CreateUser loi: %v", err)
	}
	return u
}

func TestGetUserByEmailDatRedirect301(t *testing.T) {
	s := newTestService()
	u := seedUser(t, s, "alice@example.com")
	ctx, stream := newStreamContext()

	if _, err := s.GetUserByEmail(ctx, &userv1.GetUserByEmailRequest{Email: "ALICE@example.com"}); err != nil {
		t.Fatalf("GetUserByEmail loi: %v", err)
	}

	if got := stream.Header().Get("x-http-code"); len(got) != 1 || got[0] != "301" {
		t.Errorf("x-http-code = %v, mong doi [301]", got)
	}
	want := "/v1/users/" + u.GetId()
	if got := stream.Header().Get("location"); len(got) != 1 || got[0] != want {
		t.Errorf("location = %v, mong doi [%s]", got, want)
	}
}

func TestGetUserByEmailKhongTonTaiTraNotFound(t *testing.T) {
	s := newTestService()
	ctx, _ := newStreamContext()

	_, err := s.GetUserByEmail(ctx, &userv1.GetUserByEmailRequest{Email: "nobody@example.com"})

	if status.Code(err) != codes.NotFound {
		t.Errorf("code = %v, mong doi NotFound", status.Code(err))
	}
}

func TestGetUserByEmailSaiDinhDangTraInvalidArgument(t *testing.T) {
	s := newTestService()
	ctx, _ := newStreamContext()

	_, err := s.GetUserByEmail(ctx, &userv1.GetUserByEmailRequest{Email: "khong-phai-email"})

	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("code = %v, mong doi InvalidArgument", status.Code(err))
	}
}

func TestCreateSessionDatCookieVaRedirect302(t *testing.T) {
	s := newSessionTestService()
	u := seedUser(t, s, "bob@example.com")
	ctx, stream := newStreamContext()

	if _, err := s.CreateSession(ctx, &userv1.CreateSessionRequest{Email: "bob@example.com"}); err != nil {
		t.Fatalf("CreateSession loi: %v", err)
	}

	if got := stream.Header().Get("x-http-code"); len(got) != 1 || got[0] != "302" {
		t.Errorf("x-http-code = %v, mong doi [302]", got)
	}
	want := "/v1/users/" + u.GetId()
	if got := stream.Header().Get("location"); len(got) != 1 || got[0] != want {
		t.Errorf("location = %v, mong doi [%s]", got, want)
	}

	cookies := stream.Header().Get("set-cookie")
	if len(cookies) != 1 {
		t.Fatalf("set-cookie = %v, mong doi dung 1 gia tri", cookies)
	}
	if wantCookie := "sid=tok-1; Path=/; HttpOnly; SameSite=Lax"; cookies[0] != wantCookie {
		t.Errorf("set-cookie = %q, mong doi %q", cookies[0], wantCookie)
	}
}

func TestCreateSessionEmailKhongTonTaiTraNotFound(t *testing.T) {
	s := newTestService()
	ctx, _ := newStreamContext()

	_, err := s.CreateSession(ctx, &userv1.CreateSessionRequest{Email: "nobody@example.com"})

	if status.Code(err) != codes.NotFound {
		t.Errorf("code = %v, mong doi NotFound", status.Code(err))
	}
}

// newSessionTestService them bo sinh token tat dinh len tren newTestService.
func newSessionTestService() *UserService {
	s := newTestService()

	counter := 0
	s.newToken = func() string {
		counter++
		return "tok-" + strconv.Itoa(counter)
	}
	return s
}

// withCookie mo phong request REST co header Cookie: gateway dat no vao incoming
// metadata duoi khoa grpcgateway-cookie.
func withCookie(ctx context.Context, line string) context.Context {
	return metadata.NewIncomingContext(ctx, metadata.Pairs("grpcgateway-cookie", line))
}

func TestGetCurrentUserDocPhienTuCookie(t *testing.T) {
	s := newSessionTestService()
	u := seedUser(t, s, "bob@example.com")

	ctx, _ := newStreamContext()
	if _, err := s.CreateSession(ctx, &userv1.CreateSessionRequest{Email: "bob@example.com"}); err != nil {
		t.Fatalf("CreateSession loi: %v", err)
	}

	got, err := s.GetCurrentUser(withCookie(context.Background(), "sid=tok-1"), &userv1.GetCurrentUserRequest{})
	if err != nil {
		t.Fatalf("GetCurrentUser loi: %v", err)
	}
	if got.GetId() != u.GetId() {
		t.Errorf("id = %q, mong doi %q", got.GetId(), u.GetId())
	}
	if got.GetEmail() != "bob@example.com" {
		t.Errorf("email = %q, mong doi bob@example.com", got.GetEmail())
	}
}

// Duong gRPC thuan khong co cookie; token di qua metadata authorization.
func TestGetCurrentUserDocPhienTuBearerToken(t *testing.T) {
	s := newSessionTestService()
	u := seedUser(t, s, "bob@example.com")

	ctx, _ := newStreamContext()
	if _, err := s.CreateSession(ctx, &userv1.CreateSessionRequest{Email: "bob@example.com"}); err != nil {
		t.Fatalf("CreateSession loi: %v", err)
	}

	authCtx := metadata.NewIncomingContext(context.Background(),
		metadata.Pairs("authorization", "Bearer tok-1"))

	got, err := s.GetCurrentUser(authCtx, &userv1.GetCurrentUserRequest{})
	if err != nil {
		t.Fatalf("GetCurrentUser loi: %v", err)
	}
	if got.GetId() != u.GetId() {
		t.Errorf("id = %q, mong doi %q", got.GetId(), u.GetId())
	}
}

func TestGetCurrentUserKhongCoPhienTraUnauthenticated(t *testing.T) {
	s := newSessionTestService()

	_, err := s.GetCurrentUser(context.Background(), &userv1.GetCurrentUserRequest{})

	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("code = %v, mong doi Unauthenticated", status.Code(err))
	}
}

func TestGetCurrentUserTokenSaiTraUnauthenticated(t *testing.T) {
	s := newSessionTestService()
	seedUser(t, s, "bob@example.com")

	ctx := withCookie(context.Background(), "sid=token-bia-dat")

	_, err := s.GetCurrentUser(ctx, &userv1.GetCurrentUserRequest{})

	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("code = %v, mong doi Unauthenticated", status.Code(err))
	}
}

// Token that phai kho doan; hai lan tao phien khong duoc trung nhau.
func TestNewTokenMacDinhLaNgauNhien(t *testing.T) {
	s := NewUserService(store.NewMemory())

	a, b := s.newToken(), s.newToken()

	if a == b {
		t.Errorf("hai token trung nhau: %q", a)
	}
	if len(a) < 32 {
		t.Errorf("token %q qua ngan, entropy khong du", a)
	}
}
