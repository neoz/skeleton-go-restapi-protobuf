// Package httpmeta truyen y dinh HTTP (status code, cookie, redirect) tu service
// ra grpc-gateway qua gRPC metadata.
//
// grpc-gateway lay HTTP status tu gRPC code, nen moi ket qua thanh cong deu la 200.
// De tra 201/202/301/302..., service ghi metadata `x-http-code` va ForwardResponse
// doc lai truoc khi body duoc ghi.
//
// Chay duoc tren ca hai giao thuc: handler in-process cua gateway co
// grpc.NewContextWithServerTransportStream nen grpc.SetHeader hoat dong o duong REST;
// tren duong gRPC thuan day chi la metadata thong thuong, client bo qua.
package httpmeta

import (
	"context"
	"net/http"
	"strconv"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
)

// statusKey la khoa metadata noi bo, khong bao gio ro ri ra response HTTP
// (xem OutgoingHeaderMatcher).
const statusKey = "x-http-code"

// SetStatus dat HTTP status cho response REST.
func SetStatus(ctx context.Context, code int) error {
	return grpc.SetHeader(ctx, metadata.Pairs(statusKey, strconv.Itoa(code)))
}

// SetCookie them mot header Set-Cookie.
func SetCookie(ctx context.Context, c *http.Cookie) error {
	return grpc.SetHeader(ctx, metadata.Pairs("set-cookie", c.String()))
}

// Redirect dat status 3xx kem header Location.
func Redirect(ctx context.Context, code int, location string) error {
	return grpc.SetHeader(ctx, metadata.Pairs(
		statusKey, strconv.Itoa(code),
		"location", location,
	))
}

// ForwardResponse ap dung status tu metadata. Truyen vao runtime.NewServeMux qua
// runtime.WithForwardResponseOption; gateway goi no truoc khi ghi body.
func ForwardResponse(ctx context.Context, w http.ResponseWriter, _ proto.Message) error {
	md, ok := runtime.ServerMetadataFromContext(ctx)
	if !ok {
		return nil
	}

	values := md.HeaderMD.Get(statusKey)
	if len(values) == 0 {
		return nil
	}

	code, err := strconv.Atoi(values[0])
	if err != nil || code < 100 || code > 599 {
		return nil
	}

	w.WriteHeader(code)
	return nil
}

// Cookie doc mot cookie tu request HTTP goc.
//
// Chieu vao khong can cau hinh gi: Cookie nam trong danh sach permanent header cua
// runtime.DefaultHeaderMatcher nen gateway tu dat no vao incoming metadata duoi khoa
// grpcgateway-cookie. Tren gRPC thuan khoa nay khong ton tai, ham tra false.
func Cookie(ctx context.Context, name string) (string, bool) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", false
	}

	for _, line := range md.Get(runtime.MetadataPrefix + "cookie") {
		cookies, err := http.ParseCookie(line)
		if err != nil {
			continue
		}
		for _, c := range cookies {
			if c.Name == name {
				return c.Value, true
			}
		}
	}
	return "", false
}

// OutgoingHeaderMatcher cho location va set-cookie di thang ra response thay vi
// bi boc prefix Grpc-Metadata-. Truyen vao runtime.WithOutgoingHeaderMatcher.
func OutgoingHeaderMatcher(key string) (string, bool) {
	switch key {
	case "location":
		return "Location", true
	case "set-cookie":
		return "Set-Cookie", true
	case statusKey:
		return "", false
	default:
		return runtime.MetadataHeaderPrefix + key, true
	}
}
