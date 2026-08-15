# Thiết kế: sinh REST API và OpenAPI từ gRPC proto (Go + Gin)

Ngày: 2026-08-15
Trạng thái: đã chốt, chờ viết implementation plan

## 1. Mục tiêu

Dựng một skeleton chạy được, chứng minh pipeline:

```
proto (nguồn sự thật duy nhất)
  ├─► gRPC server            (protoc-gen-go, protoc-gen-go-grpc)
  ├─► REST/JSON qua Gin      (protoc-gen-grpc-gateway)
  └─► OpenAPI 3.0 spec       (protoc-gen-openapi của gnostic)
```

Business logic viết một lần, phục vụ cả hai giao thức. Không có DB — store in-memory.

## 2. Quyết định kiến trúc

### 2.1 grpc-gateway ở chế độ in-process

Gateway được gắn bằng `RegisterUserServiceHandlerServer(ctx, mux, svc)` — gọi thẳng vào
struct service, không dial qua network.

Đánh đổi đã chấp nhận:

- **gRPC interceptor KHÔNG chạy cho request đến từ REST.** Đây là hệ quả quan trọng nhất.
- Không hỗ trợ streaming method (skeleton không có streaming).

Hệ quả về nơi đặt cross-cutting concern:

| Mối quan tâm | Đặt ở đâu | Lý do |
|---|---|---|
| Validation nghiệp vụ | Service layer | Chạy cho cả gRPC lẫn REST |
| Authorization | Service layer | Đặt ở interceptor sẽ bị REST đi vòng qua — lỗ hổng |
| Logging request | Gin middleware (REST) + gRPC interceptor (gRPC) | Mỗi giao thức có ngữ cảnh riêng |
| Panic recovery | Gin middleware (REST) + gRPC interceptor (gRPC) | Như trên |

Quy tắc: **không đặt bất kỳ logic bảo mật nào vào gRPC interceptor** trong kiến trúc này.

### 2.2 Gin là HTTP server, gateway là một handler bên trong

```go
r.Any("/v1/*any", gin.WrapH(gwmux))
```

Gin giữ các route không sinh từ proto: `/healthz`, `/docs`, `/openapi.yaml`.

### 2.3 Toolchain: buf

- `buf.yaml` khai báo dependency `buf.build/googleapis/googleapis` (cho `google/api/annotations.proto`).
- `buf generate` chạy cả 4 plugin trong một lệnh.
- Plugin dùng bản **local** được pin qua `go.mod` tool directive (Go 1.24+), gọi bằng
  `local: [go, tool, protoc-gen-xxx]`. Không phụ thuộc remote plugin của BSR — chỉ cần mạng
  một lần duy nhất lúc `buf dep update` để lấy googleapis.
- Fallback nếu mạng chặn BSR: vendor `google/api/{annotations,http}.proto` vào `third_party/`
  và trỏ `buf.yaml` vào đó thay vì `deps`.

### 2.4 Code sinh ra được commit vào repo

Thư mục `gen/` nằm trong git. `go build ./...` chạy được trên máy sạch không cài buf.

### 2.5 go_package khai báo tường minh, không dùng managed mode

`option go_package = "go-restapi-protobuf/gen/user/v1;userv1";`

Ít ma thuật hơn, dễ đọc hơn cho mục đích tham chiếu.

## 3. Cấu trúc thư mục

```
go-restapi-protobuf/
├── buf.yaml
├── buf.gen.yaml
├── buf.lock
├── go.mod
├── go.sum
├── proto/
│   └── user/v1/
│       └── user.proto
├── gen/                          # commit vào repo
│   ├── user/v1/
│   │   ├── user.pb.go
│   │   ├── user_grpc.pb.go
│   │   └── user.pb.gw.go
│   └── openapi/
│       └── openapi.yaml
├── internal/
│   ├── store/
│   │   ├── memory.go             # in-memory store, thread-safe
│   │   └── memory_test.go
│   ├── service/
│   │   ├── user.go               # impl userv1.UserServiceServer
│   │   └── user_test.go
│   ├── grpcserver/
│   │   └── server.go             # grpc.Server + interceptor logging/recovery
│   └── httpserver/
│       ├── server.go             # Gin engine, mount gateway, docs, healthz
│       └── docs.go               # trang UI cho OpenAPI
├── test/
│   └── rest_integration_test.go  # dựng server thật, gọi HTTP thật
├── cmd/
│   └── server/
│       └── main.go
└── docs/superpowers/specs/
    └── 2026-08-15-proto-to-rest-openapi-design.md
```

## 4. Proto contract

Package `user.v1`. Năm method cố ý phủ đủ các kiểu HTTP mapping để làm tài liệu tham chiếu.

| Method | HTTP annotation | Minh hoạ điều gì |
|---|---|---|
| `CreateUser` | `post: "/v1/users"`, `body: "user"` | request body ánh xạ vào field lồng |
| `GetUser` | `get: "/v1/users/{id}"` | path parameter |
| `ListUsers` | `get: "/v1/users"` | query parameter tự động sinh |
| `UpdateUser` | `patch: "/v1/users/{user.id}"`, `body: "user"` | path param lồng + `FieldMask` |
| `DeleteUser` | `delete: "/v1/users/{id}"` | trả `google.protobuf.Empty` |

Message `User`: `id` (string, server sinh UUID), `email`, `display_name`, `created_at`
(`google.protobuf.Timestamp`), `updated_at`.

`ListUsersRequest`: `page_size` (int32), `page_token` (string), `filter` (string — khớp
substring trên `email` và `display_name`). `ListUsersResponse`: `users`, `next_page_token`.

Phân trang: offset-based, `page_token` mã hoá offset dạng chuỗi số. Đủ để minh hoạ mapping
query param mà không kéo theo độ phức tạp của cursor thật.

## 5. Ánh xạ lỗi

Dùng `runtime.DefaultHTTPErrorHandler` mặc định của grpc-gateway — nó đã map `codes.X` sang
HTTP status đúng chuẩn. Không viết custom error handler ở bước này.

Service layer trả lỗi bằng `status.Error`:

| Tình huống | gRPC code | HTTP |
|---|---|---|
| Không tìm thấy user | `codes.NotFound` | 404 |
| Email rỗng hoặc sai định dạng | `codes.InvalidArgument` | 400 |
| Email đã tồn tại | `codes.AlreadyExists` | 409 |
| `update_mask` chứa path không hợp lệ | `codes.InvalidArgument` | 400 |

## 6. Cấu hình JSON

`runtime.NewServeMux` với:

```go
runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.JSONPb{
    MarshalOptions:   protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true},
    UnmarshalOptions: protojson.UnmarshalOptions{DiscardUnknown: true},
})
```

Lý do: `UseProtoNames` giữ `snake_case` khớp với proto và với OpenAPI spec sinh ra;
`EmitUnpopulated` tránh việc client không phân biệt được "field vắng mặt" và "giá trị zero".

## 7. Trang tài liệu

- `GET /openapi.yaml` — trả file `gen/openapi/openapi.yaml`, nhúng bằng `go:embed`.
- `GET /docs` — trang HTML dùng Scalar API Reference qua CDN, trỏ vào `/openapi.yaml`.
  Cần mạng để tải CDN; nếu offline vẫn có thể đọc `/openapi.yaml` trực tiếp.

## 8. Vòng đời tiến trình

`cmd/server/main.go`:

- Flag: `-http` (mặc định `:8080`), `-grpc` (mặc định `:9090`).
- Khởi tạo store → service → đăng ký vào cả gRPC server và gateway mux (cùng một instance).
- Chạy hai server song song bằng `errgroup`.
- Graceful shutdown khi nhận `SIGINT`/`SIGTERM`: `http.Server.Shutdown` +
  `grpc.Server.GracefulStop`, timeout 10s.

## 9. Kế hoạch kiểm thử (TDD)

Thứ tự viết: test trước, implementation sau, cho từng tầng.

**Tầng 1 — `internal/store`:** CRUD cơ bản, không trùng id, list có filter và phân trang,
an toàn khi gọi đồng thời (`go test -race`).

**Tầng 2 — `internal/service`:** gọi trực tiếp các method của service, assert `codes.X` cho
từng nhánh lỗi ở mục 5, assert `update_mask` chỉ cập nhật đúng field được liệt kê.

**Tầng 3 — integration REST (`test/rest_integration_test.go`):** dựng gRPC + Gin trên port
`:0`, gọi bằng `net/http` thật. Mỗi hàng trong bảng ở mục 4 có ít nhất một test:

- `POST /v1/users` với body JSON → 200, response có `id` và `created_at`.
- `GET /v1/users/{id}` với id không tồn tại → 404, body có `"code": 5`.
- `GET /v1/users?page_size=2&filter=abc` → query param vào đúng field của request message.
- `PATCH /v1/users/{id}` với `update_mask=display_name` → chỉ `display_name` đổi.
- `DELETE /v1/users/{id}` → 200, gọi lại `GET` cho 404.
- Một test khẳng định JSON dùng `snake_case` và có field zero (kiểm chứng mục 6).

**Tầng 4 — contract OpenAPI:** parse `gen/openapi/openapi.yaml`, assert có đủ 5 path và các
method tương ứng. Test này bắt trường hợp ai đó sửa proto mà quên chạy `buf generate`.

## 10. Không nằm trong phạm vi

Cố ý loại bỏ để giữ skeleton tập trung vào chủ đề codegen:

- Database, migration, Docker Compose.
- Authentication/authorization thật (chỉ ghi rõ nơi nên đặt).
- gRPC-Web, streaming, server reflection.
- `protoc-gen-validate` / `protovalidate` — validation viết tay trong service layer.
- CI pipeline.

## 11. Rủi ro đã biết

| Rủi ro | Xử lý |
|---|---|
| `buf` chưa cài trên máy | Bước đầu tiên của plan là cài và verify |
| Mạng chặn BSR khi kéo googleapis | Fallback vendor proto vào `third_party/` (mục 2.3) |
| Module path `go-restapi-protobuf` không có dấu chấm | Hợp lệ cho module cục bộ; verify bằng `go build ./...` ngay sau khi sinh code đầu tiên |
| Cú pháp `buf.gen.yaml` v2 với `local: [go, tool, ...]` | Verify bằng một lần `buf generate` thật trước khi viết phần còn lại |
