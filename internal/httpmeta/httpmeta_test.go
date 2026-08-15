package httpmeta_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/emptypb"

	"go-restapi-protobuf/internal/httpmeta"
)

// newStreamContext mo phong dung cach grpc-gateway dung ctx cho handler: co
// ServerTransportStream nen grpc.SetHeader ghi duoc header.
func newStreamContext() (context.Context, *runtime.ServerTransportStream) {
	stream := &runtime.ServerTransportStream{}
	return grpc.NewContextWithServerTransportStream(context.Background(), stream), stream
}

func TestSetStatusGhiMetadata(t *testing.T) {
	ctx, stream := newStreamContext()

	if err := httpmeta.SetStatus(ctx, http.StatusCreated); err != nil {
		t.Fatalf("SetStatus loi: %v", err)
	}

	got := stream.Header().Get("x-http-code")
	if len(got) != 1 || got[0] != "201" {
		t.Errorf("metadata x-http-code = %v, mong doi [201]", got)
	}
}

func TestRedirectGhiStatusVaLocation(t *testing.T) {
	ctx, stream := newStreamContext()

	if err := httpmeta.Redirect(ctx, http.StatusFound, "/v1/users/abc"); err != nil {
		t.Fatalf("Redirect loi: %v", err)
	}

	if got := stream.Header().Get("x-http-code"); len(got) != 1 || got[0] != "302" {
		t.Errorf("metadata x-http-code = %v, mong doi [302]", got)
	}
	if got := stream.Header().Get("location"); len(got) != 1 || got[0] != "/v1/users/abc" {
		t.Errorf("metadata location = %v, mong doi [/v1/users/abc]", got)
	}
}

func TestSetCookieGhiChuoiSerialize(t *testing.T) {
	ctx, stream := newStreamContext()

	err := httpmeta.SetCookie(ctx, &http.Cookie{
		Name:     "sid",
		Value:    "abc123",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	if err != nil {
		t.Fatalf("SetCookie loi: %v", err)
	}

	got := stream.Header().Get("set-cookie")
	if len(got) != 1 {
		t.Fatalf("metadata set-cookie = %v, mong doi dung 1 gia tri", got)
	}
	if want := "sid=abc123; Path=/; HttpOnly; SameSite=Lax"; got[0] != want {
		t.Errorf("set-cookie = %q, mong doi %q", got[0], want)
	}
}

func TestForwardResponseApDungStatus(t *testing.T) {
	md := runtime.ServerMetadata{}
	md.HeaderMD = metadata.Pairs("x-http-code", "302")
	ctx := runtime.NewServerMetadataContext(context.Background(), md)

	rec := httptest.NewRecorder()
	if err := httpmeta.ForwardResponse(ctx, rec, &emptypb.Empty{}); err != nil {
		t.Fatalf("ForwardResponse loi: %v", err)
	}

	if rec.Code != http.StatusFound {
		t.Errorf("status = %d, mong doi 302", rec.Code)
	}
}

func TestForwardResponseGiuNguyenKhiKhongCoMetadata(t *testing.T) {
	rec := httptest.NewRecorder()

	if err := httpmeta.ForwardResponse(context.Background(), rec, &emptypb.Empty{}); err != nil {
		t.Fatalf("ForwardResponse loi: %v", err)
	}

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, mong doi 200 khi khong co x-http-code", rec.Code)
	}
}

func TestForwardResponseBoQuaGiaTriKhongHopLe(t *testing.T) {
	md := runtime.ServerMetadata{}
	md.HeaderMD = metadata.Pairs("x-http-code", "khong-phai-so")
	ctx := runtime.NewServerMetadataContext(context.Background(), md)

	rec := httptest.NewRecorder()
	if err := httpmeta.ForwardResponse(ctx, rec, &emptypb.Empty{}); err != nil {
		t.Fatalf("ForwardResponse loi: %v", err)
	}

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, mong doi 200 khi x-http-code khong parse duoc", rec.Code)
	}
}

func TestOutgoingHeaderMatcher(t *testing.T) {
	cases := []struct {
		key      string
		wantName string
		wantOK   bool
	}{
		{"set-cookie", "Set-Cookie", true},
		{"location", "Location", true},
		// Tin hieu noi bo, khong duoc ro ri ra response.
		{"x-http-code", "", false},
		// Khoa khac giu hanh vi mac dinh cua grpc-gateway.
		{"trace-id", "Grpc-Metadata-trace-id", true},
	}

	for _, tc := range cases {
		gotName, gotOK := httpmeta.OutgoingHeaderMatcher(tc.key)
		if gotOK != tc.wantOK || (tc.wantOK && gotName != tc.wantName) {
			t.Errorf("OutgoingHeaderMatcher(%q) = (%q, %v), mong doi (%q, %v)",
				tc.key, gotName, gotOK, tc.wantName, tc.wantOK)
		}
	}
}

// grpc-gateway dua header Cookie vao incoming metadata duoi khoa grpcgateway-cookie
// (Cookie nam trong danh sach permanent header cua DefaultHeaderMatcher).
func newCookieContext(line string) context.Context {
	return metadata.NewIncomingContext(context.Background(),
		metadata.Pairs("grpcgateway-cookie", line))
}

func TestCookieDocDuocGiaTri(t *testing.T) {
	ctx := newCookieContext("theme=dark; sid=abc123; lang=vi")

	got, ok := httpmeta.Cookie(ctx, "sid")

	if !ok {
		t.Fatal("khong tim thay cookie sid")
	}
	if got != "abc123" {
		t.Errorf("sid = %q, mong doi abc123", got)
	}
}

func TestCookieKhongCoTenCanTim(t *testing.T) {
	ctx := newCookieContext("theme=dark")

	if got, ok := httpmeta.Cookie(ctx, "sid"); ok {
		t.Errorf("tim thay sid = %q, mong doi khong co", got)
	}
}

func TestCookieKhongCoMetadata(t *testing.T) {
	if got, ok := httpmeta.Cookie(context.Background(), "sid"); ok {
		t.Errorf("tim thay sid = %q khi khong co metadata", got)
	}
}

func TestCookieHongKhongLamSap(t *testing.T) {
	ctx := newCookieContext("== khong phai cookie ==")

	if _, ok := httpmeta.Cookie(ctx, "sid"); ok {
		t.Error("cookie hong ma van bao tim thay")
	}
}
