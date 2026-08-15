package grpcserver_test

import (
	"context"
	"net"
	"net/http"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	userv1 "go-restapi-protobuf/gen/user/v1"
	"go-restapi-protobuf/internal/grpcserver"
	"go-restapi-protobuf/internal/service"
	"go-restapi-protobuf/internal/store"
)

// newClient dung mot gRPC server that tren ket noi in-memory bufconn.
func newClient(t *testing.T) userv1.UserServiceClient {
	t.Helper()

	lis := bufconn.Listen(1024 * 1024)
	srv := grpcserver.New(service.NewUserService(store.NewMemory()))

	go func() {
		_ = srv.Serve(lis)
	}()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("khong tao duoc client: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return userv1.NewUserServiceClient(conn)
}

func TestGRPCCreateAndGet(t *testing.T) {
	client := newClient(t)
	ctx := context.Background()

	created, err := client.CreateUser(ctx, &userv1.CreateUserRequest{
		User: &userv1.User{Email: "alice@example.com", DisplayName: "Alice"},
	})
	if err != nil {
		t.Fatalf("CreateUser loi: %v", err)
	}
	if created.GetId() == "" {
		t.Fatal("server phai sinh id")
	}

	got, err := client.GetUser(ctx, &userv1.GetUserRequest{Id: created.GetId()})
	if err != nil {
		t.Fatalf("GetUser loi: %v", err)
	}
	if got.GetEmail() != "alice@example.com" {
		t.Errorf("email = %q, mong doi alice@example.com", got.GetEmail())
	}
}

func TestGRPCPropagatesNotFoundCode(t *testing.T) {
	client := newClient(t)

	_, err := client.GetUser(context.Background(), &userv1.GetUserRequest{Id: "khong-ton-tai"})

	if status.Code(err) != codes.NotFound {
		t.Errorf("code = %v, mong doi NotFound", status.Code(err))
	}
}

// Cac rpc dung httpmeta van chay binh thuong tren gRPC thuan: metadata chi la header,
// client nhan duoc neu muon nhung khong bat buoc doc.
func TestGRPCCreateSessionTraMetadataDangHeader(t *testing.T) {
	client := newClient(t)
	ctx := context.Background()

	created, err := client.CreateUser(ctx, &userv1.CreateUserRequest{
		User: &userv1.User{Email: "bob@example.com", DisplayName: "Bob"},
	})
	if err != nil {
		t.Fatalf("CreateUser loi: %v", err)
	}

	var header metadata.MD
	if _, err := client.CreateSession(ctx,
		&userv1.CreateSessionRequest{Email: "bob@example.com"},
		grpc.Header(&header),
	); err != nil {
		t.Fatalf("CreateSession loi: %v", err)
	}

	if got, want := header.Get("location"), "/v1/users/"+created.GetId(); len(got) != 1 || got[0] != want {
		t.Errorf("header location = %v, mong doi [%s]", got, want)
	}
	if got := header.Get("set-cookie"); len(got) != 1 {
		t.Errorf("header set-cookie = %v, mong doi dung 1 gia tri", got)
	}
}

// Duong gRPC thuan khong co cookie: token phien di qua metadata authorization.
// Cung mot ham service phuc vu ca hai giao thuc.
func TestGRPCGetCurrentUserQuaBearerToken(t *testing.T) {
	client := newClient(t)
	ctx := context.Background()

	created, err := client.CreateUser(ctx, &userv1.CreateUserRequest{
		User: &userv1.User{Email: "carol@example.com", DisplayName: "Carol"},
	})
	if err != nil {
		t.Fatalf("CreateUser loi: %v", err)
	}

	var header metadata.MD
	if _, err := client.CreateSession(ctx,
		&userv1.CreateSessionRequest{Email: "carol@example.com"},
		grpc.Header(&header),
	); err != nil {
		t.Fatalf("CreateSession loi: %v", err)
	}

	setCookie := header.Get("set-cookie")
	if len(setCookie) != 1 {
		t.Fatalf("set-cookie = %v, mong doi dung 1 gia tri", setCookie)
	}
	cookie, err := http.ParseSetCookie(setCookie[0])
	if err != nil {
		t.Fatalf("parse set-cookie loi: %v", err)
	}

	authCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+cookie.Value)

	got, err := client.GetCurrentUser(authCtx, &userv1.GetCurrentUserRequest{})
	if err != nil {
		t.Fatalf("GetCurrentUser loi: %v", err)
	}
	if got.GetId() != created.GetId() {
		t.Errorf("id = %q, mong doi %q", got.GetId(), created.GetId())
	}
}

func TestGRPCGetCurrentUserKhongCoTokenTraUnauthenticated(t *testing.T) {
	client := newClient(t)

	_, err := client.GetCurrentUser(context.Background(), &userv1.GetCurrentUserRequest{})

	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("code = %v, mong doi Unauthenticated", status.Code(err))
	}
}
