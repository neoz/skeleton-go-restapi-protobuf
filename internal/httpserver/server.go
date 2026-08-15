// Package httpserver dung Gin engine va gan grpc-gateway o che do in-process.
//
// Che do in-process (RegisterUserServiceHandlerServer) goi thang vao service, khong dial
// qua network. He qua: gRPC interceptor khong chay cho request REST.
package httpserver

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/protobuf/encoding/protojson"

	userv1 "go-restapi-protobuf/gen/user/v1"
	"go-restapi-protobuf/internal/httpmeta"
)

func New(svc userv1.UserServiceServer) (*gin.Engine, error) {
	gwmux := runtime.NewServeMux(
		runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.JSONPb{
			MarshalOptions: protojson.MarshalOptions{
				// Giu snake_case cho khop voi proto va voi OpenAPI sinh bang naming=proto.
				UseProtoNames: true,
				// Emit ca field zero de client phan biet duoc "vang mat" va "gia tri zero".
				EmitUnpopulated: true,
			},
			UnmarshalOptions: protojson.UnmarshalOptions{DiscardUnknown: true},
		}),
		// Cho service dat HTTP status (201, 301, 302...) va cookie qua metadata.
		runtime.WithForwardResponseOption(httpmeta.ForwardResponse),
		runtime.WithOutgoingHeaderMatcher(httpmeta.OutgoingHeaderMatcher),
	)

	if err := userv1.RegisterUserServiceHandlerServer(context.Background(), gwmux, svc); err != nil {
		return nil, err
	}

	engine := gin.New()
	engine.Use(gin.Logger(), gin.Recovery())

	engine.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	registerDocs(engine)

	engine.Any("/v1/*any", gin.WrapH(gwmux))

	return engine, nil
}
