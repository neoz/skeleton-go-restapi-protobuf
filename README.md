# go-restapi-protobuf

Skeleton minh hoạ pipeline: **một file proto duy nhất** sinh ra đồng thời gRPC server,
REST/JSON API phục vụ qua Gin, và OpenAPI 3.0 spec.

```
proto/user/v1/user.proto
        │
        │  buf generate
        ├──► gen/user/v1/user.pb.go       messages
        ├──► gen/user/v1/user_grpc.pb.go  gRPC client/server
        ├──► gen/user/v1/user.pb.gw.go    REST transcoding handler
        └──► gen/openapi/openapi.yaml     OpenAPI 3.0.3
```

Business logic viết **một lần** trong `internal/service`, phục vụ cả hai giao thức.

## Chạy

```powershell
go run ./cmd/server
```

| Địa chỉ | Nội dung |
|---|---|
| `http://localhost:8080/v1/users` | REST API |
| `http://localhost:8080/docs` | Scalar API Reference (cần mạng để tải CDN) |
| `http://localhost:8080/openapi.yaml` | OpenAPI spec thô |
| `http://localhost:8080/healthz` | Health check |
| `localhost:9090` | gRPC |

Đổi cổng: `go run ./cmd/server -http :3000 -grpc :3001`

Thử nhanh:

```powershell
curl.exe -X POST http://localhost:8080/v1/users -H "Content-Type: application/json" -d '{\"email\":\"alice@example.com\",\"display_name\":\"Alice\"}'
curl.exe http://localhost:8080/v1/users
```

## Sinh lại code từ proto

Cần [buf](https://buf.build) (một binary):

```powershell
go install github.com/bufbuild/buf/cmd/buf@v1.72.0
buf lint
buf generate
```

Bốn plugin codegen được pin trong `go.mod` qua `tool` directive, `buf.gen.yaml` gọi chúng
bằng `local: [go, tool, protoc-gen-xxx]` — không cần cài plugin riêng.

Thư mục `gen/` **được commit vào repo**, nên `go build ./...` chạy được trên máy không có buf.

## Vòng lặp phát triển

1. Sửa `proto/user/v1/user.proto` (thêm rpc + annotation `google.api.http`)
2. `buf generate`
3. Implement method mới trong `internal/service/user.go`

Không viết route HTTP bằng tay — route sinh ra từ annotation trong proto.

## Các kiểu ánh xạ HTTP có sẵn làm tham chiếu

| Method | Annotation | Minh hoạ |
|---|---|---|
| `CreateUser` | `post: "/v1/users"`, `body: "user"` | body JSON vào field lồng |
| `GetUser` | `get: "/v1/users/{id}"` | path parameter |
| `ListUsers` | `get: "/v1/users"` | query parameter tự sinh (`?page_size=2&filter=bob`) |
| `UpdateUser` | `patch: "/v1/users/{user.id}"`, `body: "user"` | path param lồng + `FieldMask` (`?update_mask=display_name`) |
| `DeleteUser` | `delete: "/v1/users/{id}"` | trả `google.protobuf.Empty` |

Ánh xạ lỗi do grpc-gateway lo tự động:

| Service trả | HTTP |
|---|---|
| `codes.InvalidArgument` | 400 |
| `codes.NotFound` | 404 |
| `codes.AlreadyExists` | 409 |

## Cấu trúc

```
proto/user/v1/user.proto     nguồn sự thật duy nhất
gen/                         code sinh ra (không sửa tay, trừ openapi/embed.go)
internal/store/              lưu trữ in-memory, không biết gì về proto
internal/service/            business logic, implement UserServiceServer
internal/grpcserver/         grpc.Server + interceptor logging/recovery
internal/httpserver/         Gin engine + mount gateway + docs
cmd/server/                  entrypoint, chạy song song hai server
test/                        integration test REST + contract test OpenAPI
docs/superpowers/            spec thiết kế và implementation plan
```

## Test

```powershell
go test ./... -race
```

41 test: 11 store, 12 service, 2 gRPC qua `bufconn`, 5 HTTP server, 3 contract OpenAPI,
8 integration REST phủ đủ 5 kiểu ánh xạ trong bảng trên.

## Ba điều cần biết trước khi mở rộng

**1. Không đặt authentication/authorization vào gRPC interceptor.**

Gateway chạy ở chế độ **in-process** (`RegisterUserServiceHandlerServer`) — nó gọi thẳng vào
struct service, không dial qua network. Hệ quả: gRPC interceptor **không thấy** request đến
từ REST. Auth đặt ở interceptor sẽ bị đường REST đi vòng qua.

| Mối quan tâm | Đặt ở đâu |
|---|---|
| Validation, authorization | `internal/service` — chạy cho cả hai giao thức |
| Logging, panic recovery | Gin middleware (REST) + gRPC interceptor (gRPC) |

Chế độ in-process cũng không hỗ trợ streaming. Cần streaming hoặc muốn interceptor áp dụng
cho cả hai đường thì đổi sang `RegisterUserServiceHandlerFromEndpoint` (dial loopback).

**2. `buf.gen.yaml` không được bật `clean: true`.**

`gen/openapi/embed.go` là file viết tay duy nhất nằm trong `gen/`; `clean` sẽ xoá mất nó.

**3. Đổi version Scalar thì phải tính lại SRI hash.**

`internal/httpserver/docs.go` pin version bundle kèm `integrity="sha384-..."`. Cách tính hash
ghi trong comment của file đó.

## Ghi chú cấu hình

- **JSON convention:** `snake_case` (`UseProtoNames: true`) và emit cả field zero
  (`EmitUnpopulated: true`), để client phân biệt được "field vắng mặt" và "giá trị zero".
  OpenAPI sinh với `naming=proto` để khớp — có test bắt lỗi nếu lệch.
- **buf lint:** trừ `RPC_RESPONSE_STANDARD_NAME` và `RPC_REQUEST_RESPONSE_UNIQUE` vì hai rule
  này xung đột với style Google AIP mà `google.api.http` đi theo (rpc trả thẳng resource
  `User` thay vì bọc trong `GetUserResponse`).
- **Store là in-memory:** dữ liệu mất khi restart. Đây là skeleton về codegen, không phải
  về persistence.
