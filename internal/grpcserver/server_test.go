package grpcserver_test

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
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
