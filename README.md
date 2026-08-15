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
| `GetUserByEmail` | `get: "/v1/users:byEmail"` | custom verb + **301** kèm `Location` |
| `CreateSession` | `post: "/v1/sessions"`, `body: "*"` | **302** kèm `Location` và `Set-Cookie` |
| `GetCurrentUser` | `get: "/v1/users/me"` | đọc cookie **từ** request, 401 nếu thiếu |

Ánh xạ lỗi do grpc-gateway lo tự động:

| Service trả | HTTP |
|---|---|
| `codes.InvalidArgument` | 400 |
| `codes.NotFound` | 404 |
| `codes.AlreadyExists` | 409 |

## Trả HTTP status khác 200, redirect và cookie

grpc-gateway lấy status từ gRPC code, nên mọi kết quả thành công đều là 200 và mọi header
metadata bị bọc prefix `Grpc-Metadata-`. `internal/httpmeta` gỡ cả hai giới hạn đó.

Trong service:

```go
httpmeta.SetStatus(ctx, http.StatusCreated)                    // 201
httpmeta.SetCookie(ctx, &http.Cookie{Name: "sid", Value: id})  // Set-Cookie
httpmeta.Redirect(ctx, http.StatusFound, "/v1/users/"+id)      // 302 + Location
```

Cơ chế: service ghi metadata `x-http-code`, `location`, `set-cookie` qua `grpc.SetHeader`;
`httpmeta.ForwardResponse` đọc lại và gọi `w.WriteHeader` trước khi body được ghi;
`httpmeta.OutgoingHeaderMatcher` cho `Location`/`Set-Cookie` đi thẳng và chặn `x-http-code`
rò rỉ ra client. Hai option này gắn vào `runtime.NewServeMux` trong `internal/httpserver`.

Redirect không phải cơ chế riêng — nó chỉ là status tuỳ ý cộng header `Location`. Cùng
đường này dùng được cho 201, 202, 204.

**Chạy trên cả hai giao thức.** Dù gateway ở chế độ in-process, handler sinh ra vẫn gắn
`grpc.NewContextWithServerTransportStream` nên `grpc.SetHeader` hoạt động ở đường REST.
Trên gRPC thuần đây chỉ là header metadata bình thường — có test bufconn chứng minh.

**Spec phải khai báo tay.** Status 3xx và response header không sinh được từ
`google.api.http`; chúng đến từ annotation `gnostic.openapi.v3.operation` trong proto
(xem `GetUserByEmail`). `protoc-gen-openapi` merge annotation này vào operation, nên `200`
và `default` vẫn còn bên cạnh `301`/`302`. Contract test trong `test/` bắt trường hợp
annotation bị xoá hoặc `gen/` bị cũ.

**Đừng dùng `runtime.HTTPStatusError`** để đổi status của lỗi. Nó không phải `status.Status`,
nên đường gRPC sẽ thấy `codes.Unknown` — đánh đổi tính "một service phục vụ hai giao thức"
lấy một status code. Đường lỗi cứ để nguyên bảng ánh xạ ở trên.

## Đọc cookie: chiều ngược lại

`POST /v1/sessions` → cookie `sid` → `GET /v1/users/me` dùng chính cookie đó.

Chiều vào **không cần cấu hình gì**: `Cookie` nằm trong danh sách permanent header của
`runtime.DefaultHeaderMatcher`, nên gateway tự đưa nó vào incoming metadata dưới khoá
`grpcgateway-cookie`. `httpmeta.Cookie(ctx, "sid")` chỉ việc parse ra.

```go
token, ok := httpmeta.Cookie(ctx, "sid")   // duong REST
// duong gRPC thuan khong co cookie: token di qua metadata `authorization: Bearer ...`
```

Session lookup nằm ở `internal/service`, đúng như quy tắc ở mục "Ba điều cần biết" bên dưới:
gateway chạy in-process nên interceptor gRPC không thấy request REST, còn `GetCurrentUser`
thì cả hai giao thức đều phải đi qua. Thiếu hoặc sai token → `codes.Unauthenticated`, tự
thành 401 mà không cần `httpmeta`.

Token sinh bằng `crypto/rand` 256 bit chứ không phải `uuid`: token phiên là bí mật, không
phải định danh.

**Bẫy thứ tự route.** `/v1/users/me` phải khai báo **sau** `GetUser` trong proto.
`runtime.ServeMux.Handle` *prepend* handler, nên rpc khai báo sau được thử trước; đặt trước
thì `"me"` rơi vào `/v1/users/{id}` và trả 404. Có test integration khoá hành vi này —
nó assert 401 chứ không phải 404 chính vì lý do đó.

## Cấu trúc

```
proto/user/v1/user.proto     nguồn sự thật duy nhất
gen/                         code sinh ra (không sửa tay, trừ openapi/embed.go)
internal/store/              lưu trữ in-memory (user + phiên), không biết gì về proto
internal/service/            business logic, implement UserServiceServer
internal/httpmeta/           status/cookie/redirect truyền qua gRPC metadata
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

79 test: 17 store, 22 service, 11 httpmeta, 5 gRPC qua `bufconn`, 5 HTTP server,
5 contract OpenAPI, 14 integration REST phủ đủ 8 kiểu ánh xạ trong bảng trên.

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
- **Response 3xx vẫn có body:** gateway luôn marshal message rồi ghi ra sau khi status đã
  set, nên một redirect trả kèm `{}`. Trình duyệt bỏ qua; muốn body rỗng thật thì phải trả
  `google.api.HttpBody` và bọc `runtime.SetHTTPBodyMarshaler`.
- **`CreateSession` KHÔNG xác thực gì cả.** Chỉ cần email là lấy được phiên — ai biết email
  người khác thì vào được tài khoản của họ. Đây là minh hoạ đường đi của `Set-Cookie`, không
  phải mô hình đăng nhập; **đừng sao chép vào hệ thống thật**. Muốn thành đăng nhập thật:
  thêm `PasswordHash` vào `store.User`, so bằng bcrypt/argon2 trước khi tạo phiên, và trả
  cùng một lỗi `Unauthenticated` cho cả email sai lẫn mật khẩu sai.
- **Cookie không đặt `Secure`** vì server chạy HTTP thuần trên localhost; bật lên thì browser
  không bao giờ gửi lại cookie. Chạy sau TLS thì phải thêm `Secure: true`.
- **Phiên là tối giản:** `internal/store/session.go` chỉ ánh xạ `token -> userID` trong bộ
  nhớ. Không có hạn sử dụng, không có logout, mất khi restart.
