# Skeleton proto → gRPC + REST + OpenAPI: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Dựng một skeleton Go chạy được, trong đó một file proto duy nhất sinh ra đồng thời gRPC server, REST/JSON API phục vụ qua Gin, và OpenAPI 3.0 spec.

**Architecture:** Business logic nằm trong `internal/service` implement interface `userv1.UserServiceServer` do protoc sinh ra. gRPC server đăng ký service đó trực tiếp. grpc-gateway gắn **in-process** (`RegisterUserServiceHandlerServer`) vào một `runtime.ServeMux`, và mux đó được mount vào Gin bằng `gin.WrapH`. Hai server chạy song song trên hai port, dùng chung một instance service.

**Tech Stack:** Go 1.26.4, buf, protoc-gen-go, protoc-gen-go-grpc, grpc-gateway v2, gnostic protoc-gen-openapi, Gin, in-memory store.

**Spec:** `docs/superpowers/specs/2026-08-15-proto-to-rest-openapi-design.md`

## Global Constraints

Mọi task đều ngầm chịu các ràng buộc sau.

- Module path: `go-restapi-protobuf` (không có domain — module cục bộ, không publish).
- Go toolchain: 1.26.4 (đã cài, `go version` xác nhận).
- Version pin (đã kiểm chứng tồn tại trên `proxy.golang.org` ngày 2026-08-15):
  - `github.com/bufbuild/buf/cmd/buf@v1.72.0`
  - `google.golang.org/protobuf@v1.36.12` (chứa `cmd/protoc-gen-go`)
  - `google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2` (đây là bản mới nhất tồn tại)
  - `github.com/grpc-ecosystem/grpc-gateway/v2@v2.30.0`
  - `github.com/google/gnostic/cmd/protoc-gen-openapi@v0.7.1`
  - `github.com/gin-gonic/gin@v1.12.0`
  - `google.golang.org/grpc@v1.83.0` (KHÔNG dùng `v1.84.0-dev` — pre-release)
  - `github.com/google/uuid@v1.6.0`
- **Không đặt logic bảo mật vào gRPC interceptor.** Gateway chạy in-process nên interceptor
  không thấy request đến từ REST. Validation và authorization phải nằm trong service layer.
- JSON convention: `snake_case` (`protojson.MarshalOptions{UseProtoNames: true}`) và emit
  field zero (`EmitUnpopulated: true`). OpenAPI phải sinh với `naming=proto` để khớp.
- Thư mục `gen/` được commit vào git.
- **Không bật `clean: true` trong `buf.gen.yaml`** — `gen/openapi/embed.go` là file viết tay
  duy nhất nằm trong `gen/`, `clean` sẽ xoá mất nó.
- Shell là PowerShell trên Windows. Mọi lệnh trong plan viết theo cú pháp PowerShell.
- Không tạo file `.md` tài liệu ngoài spec và plan này.

---

## File Structure

| File | Trách nhiệm |
|---|---|
| `buf.yaml` | Khai báo module proto và dependency googleapis |
| `buf.gen.yaml` | Cấu hình 4 plugin codegen |
| `proto/user/v1/user.proto` | Nguồn sự thật duy nhất: message, service, HTTP mapping |
| `gen/user/v1/*.pb.go` | Code sinh ra (không sửa tay) |
| `gen/openapi/openapi.yaml` | OpenAPI 3.0 sinh ra (không sửa tay) |
| `gen/openapi/embed.go` | File viết tay duy nhất trong `gen/`: nhúng spec vào binary |
| `internal/store/memory.go` | Lưu trữ in-memory thread-safe, không biết gì về proto |
| `internal/service/user.go` | Implement `userv1.UserServiceServer`; validation; ánh xạ lỗi sang gRPC code |
| `internal/service/convert.go` | Chuyển đổi `store.User` ↔ `userv1.User` |
| `internal/grpcserver/server.go` | Dựng `*grpc.Server` + interceptor logging/recovery |
| `internal/httpserver/server.go` | Dựng Gin engine, mount gateway mux, healthz |
| `internal/httpserver/docs.go` | Route `/openapi.yaml` và `/docs` |
| `cmd/server/main.go` | Flag, wiring, chạy song song hai server, graceful shutdown |
| `test/openapi_contract_test.go` | Khẳng định spec sinh ra phủ đủ 5 operation |
| `test/rest_integration_test.go` | Gọi HTTP thật, khẳng định từng kiểu HTTP mapping |

---

## Task 1: Bootstrap toolchain, proto contract, và pipeline codegen

Task này chốt toàn bộ rủi ro ở mục 11 của spec: buf chưa cài, cú pháp `buf.gen.yaml` v2,
module path không có dấu chấm, và khả năng kéo googleapis từ BSR.

**Files:**
- Create: `.gitignore`
- Create: `go.mod` (qua `go mod init`)
- Create: `buf.yaml`
- Create: `buf.gen.yaml`
- Create: `proto/user/v1/user.proto`
- Create: `test/openapi_contract_test.go`
- Generated: `gen/user/v1/user.pb.go`, `gen/user/v1/user_grpc.pb.go`, `gen/user/v1/user.pb.gw.go`, `gen/openapi/openapi.yaml`

**Interfaces:**
- Consumes: không có (task đầu tiên).
- Produces: package `userv1` (import path `go-restapi-protobuf/gen/user/v1`) với interface
  `userv1.UserServiceServer` gồm 5 method:
  - `CreateUser(context.Context, *userv1.CreateUserRequest) (*userv1.User, error)`
  - `GetUser(context.Context, *userv1.GetUserRequest) (*userv1.User, error)`
  - `ListUsers(context.Context, *userv1.ListUsersRequest) (*userv1.ListUsersResponse, error)`
  - `UpdateUser(context.Context, *userv1.UpdateUserRequest) (*userv1.User, error)`
  - `DeleteUser(context.Context, *userv1.DeleteUserRequest) (*emptypb.Empty, error)`
  - struct nhúng bắt buộc: `userv1.UnimplementedUserServiceServer`
  - hàm đăng ký: `userv1.RegisterUserServiceServer(*grpc.Server, UserServiceServer)` và
    `userv1.RegisterUserServiceHandlerServer(context.Context, *runtime.ServeMux, UserServiceServer) error`

- [ ] **Step 1: Khởi tạo module và .gitignore**

```powershell
go mod init go-restapi-protobuf
```

Tạo `.gitignore`:

```gitignore
bin/
*.exe
```

- [ ] **Step 2: Cài buf**

```powershell
go install github.com/bufbuild/buf/cmd/buf@v1.72.0
buf --version
```

Expected: in ra `1.72.0`. (`GOPATH\bin` đã nằm trong `PATH` — đã kiểm chứng.)

- [ ] **Step 3: Pin 4 plugin codegen vào go.mod bằng tool directive**

```powershell
go get -tool google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go get -tool google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
go get -tool github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway@v2.30.0
go get -tool github.com/google/gnostic/cmd/protoc-gen-openapi@v0.7.1
go tool
```

Expected: lệnh `go tool` liệt kê đủ 4 tên `protoc-gen-go`, `protoc-gen-go-grpc`,
`protoc-gen-grpc-gateway`, `protoc-gen-openapi`.

- [ ] **Step 4: Viết buf.yaml và kéo dependency googleapis**

`buf.yaml`:

```yaml
version: v2
modules:
  - path: proto
deps:
  - buf.build/googleapis/googleapis
lint:
  use:
    - STANDARD
breaking:
  use:
    - FILE
```

```powershell
buf dep update
```

Expected: sinh ra `buf.lock`.

Nếu bước này fail vì mạng chặn BSR: bỏ khối `deps`, tải thủ công
`google/api/annotations.proto`, `google/api/http.proto` từ repo googleapis vào
`third_party/google/api/`, và đổi `modules` thành:

```yaml
modules:
  - path: proto
  - path: third_party
```

- [ ] **Step 5: Viết proto contract đầy đủ**

`proto/user/v1/user.proto`:

```protobuf
syntax = "proto3";

package user.v1;

import "google/api/annotations.proto";
import "google/protobuf/empty.proto";
import "google/protobuf/field_mask.proto";
import "google/protobuf/timestamp.proto";

option go_package = "go-restapi-protobuf/gen/user/v1;userv1";

// UserService minh hoa day du cac kieu anh xa HTTP cua grpc-gateway.
service UserService {
  // Body JSON anh xa vao field long `user`.
  rpc CreateUser(CreateUserRequest) returns (User) {
    option (google.api.http) = {
      post: "/v1/users"
      body: "user"
    };
  }

  // Path parameter.
  rpc GetUser(GetUserRequest) returns (User) {
    option (google.api.http) = {get: "/v1/users/{id}"};
  }

  // Cac field khong nam trong path tu dong tro thanh query parameter.
  rpc ListUsers(ListUsersRequest) returns (ListUsersResponse) {
    option (google.api.http) = {get: "/v1/users"};
  }

  // Path parameter long + FieldMask truyen qua query `?update_mask=...`.
  rpc UpdateUser(UpdateUserRequest) returns (User) {
    option (google.api.http) = {
      patch: "/v1/users/{user.id}"
      body: "user"
    };
  }

  rpc DeleteUser(DeleteUserRequest) returns (google.protobuf.Empty) {
    option (google.api.http) = {delete: "/v1/users/{id}"};
  }
}

message User {
  string id = 1;
  string email = 2;
  string display_name = 3;
  google.protobuf.Timestamp created_at = 4;
  google.protobuf.Timestamp updated_at = 5;
}

message CreateUserRequest {
  User user = 1;
}

message GetUserRequest {
  string id = 1;
}

message ListUsersRequest {
  int32 page_size = 1;
  string page_token = 2;
  // Khop substring, khong phan biet hoa thuong, tren email va display_name.
  string filter = 3;
}

message ListUsersResponse {
  repeated User users = 1;
  string next_page_token = 2;
}

message UpdateUserRequest {
  User user = 1;
  google.protobuf.FieldMask update_mask = 2;
}

message DeleteUserRequest {
  string id = 1;
}
```

- [ ] **Step 6: Viết buf.gen.yaml**

`buf.gen.yaml`:

```yaml
version: v2
# KHONG bat `clean: true`: gen/openapi/embed.go la file viet tay.
plugins:
  - local: [go, tool, protoc-gen-go]
    out: gen
    opt: paths=source_relative
  - local: [go, tool, protoc-gen-go-grpc]
    out: gen
    opt: paths=source_relative
  - local: [go, tool, protoc-gen-grpc-gateway]
    out: gen
    opt: paths=source_relative
  - local: [go, tool, protoc-gen-openapi]
    out: gen/openapi
    opt:
      - naming=proto
      - title=User API
      - version=1.0.0
```

`naming=proto` là bắt buộc: nó giữ tên field `snake_case` trong OpenAPI để khớp với
`UseProtoNames: true` ở tầng marshaler.

- [ ] **Step 7: Lint và generate**

```powershell
buf lint
buf generate
Get-ChildItem -Recurse gen | Select-Object FullName
```

Expected: 4 file xuất hiện — `gen/user/v1/user.pb.go`, `gen/user/v1/user_grpc.pb.go`,
`gen/user/v1/user.pb.gw.go`, `gen/openapi/openapi.yaml`.

Nếu buf báo lỗi ở dạng `local` là mảng: fallback sang cài binary trực tiếp và dùng dạng chuỗi.

```powershell
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway@v2.30.0
go install github.com/google/gnostic/cmd/protoc-gen-openapi@v0.7.1
```

rồi đổi mỗi `local: [go, tool, protoc-gen-xxx]` thành `local: protoc-gen-xxx`.

- [ ] **Step 8: Xác minh code sinh ra biên dịch được**

```powershell
go mod tidy
go build ./...
```

Expected: không lỗi. Đây là điểm kiểm chứng cho rủi ro "module path không có dấu chấm".

- [ ] **Step 9: Xem operationId thực tế trong spec sinh ra**

```powershell
Select-String -Path gen/openapi/openapi.yaml -Pattern 'operationId|^\s{4}/' | Select-Object -First 20
```

Ghi lại danh sách `operationId`. Kỳ vọng dạng `UserService_CreateUser`. Nếu output khác,
sửa lại hằng `wantOperations` ở Step 10 cho khớp — test phải phản ánh output thật.

- [ ] **Step 10: Viết contract test cho OpenAPI**

```powershell
go get gopkg.in/yaml.v3@v3.0.1
```

`test/openapi_contract_test.go`:

```go
package test

import (
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

type openAPIDoc struct {
	OpenAPI string                                  `yaml:"openapi"`
	Paths   map[string]map[string]openAPIOperation  `yaml:"paths"`
}

type openAPIOperation struct {
	OperationID string `yaml:"operationId"`
}

func loadSpec(t *testing.T) openAPIDoc {
	t.Helper()

	raw, err := os.ReadFile("../gen/openapi/openapi.yaml")
	if err != nil {
		t.Fatalf("khong doc duoc openapi.yaml, da chay `buf generate` chua? %v", err)
	}

	var doc openAPIDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("openapi.yaml khong parse duoc: %v", err)
	}
	return doc
}

func TestSpecIsOpenAPI3(t *testing.T) {
	doc := loadSpec(t)

	if len(doc.OpenAPI) == 0 || doc.OpenAPI[0] != '3' {
		t.Fatalf("mong doi OpenAPI 3.x, nhan duoc %q", doc.OpenAPI)
	}
}

func TestSpecCoversEveryRPC(t *testing.T) {
	doc := loadSpec(t)

	got := make(map[string]bool)
	for _, item := range doc.Paths {
		for _, op := range item {
			if op.OperationID != "" {
				got[op.OperationID] = true
			}
		}
	}

	wantOperations := []string{
		"UserService_CreateUser",
		"UserService_GetUser",
		"UserService_ListUsers",
		"UserService_UpdateUser",
		"UserService_DeleteUser",
	}
	for _, want := range wantOperations {
		if !got[want] {
			t.Errorf("spec thieu operationId %q; spec dang co: %v", want, keysOf(got))
		}
	}
}

func TestSpecUsesProtoFieldNaming(t *testing.T) {
	raw, err := os.ReadFile("../gen/openapi/openapi.yaml")
	if err != nil {
		t.Fatalf("khong doc duoc openapi.yaml: %v", err)
	}

	// naming=proto phai giu snake_case; neu thay camelCase la cau hinh plugin sai.
	if !contains(string(raw), "display_name") {
		t.Error("spec khong chua field display_name, kiem tra opt naming=proto trong buf.gen.yaml")
	}
	if contains(string(raw), "displayName") {
		t.Error("spec chua displayName, opt naming=proto chua duoc ap dung")
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func keysOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
```

- [ ] **Step 11: Chạy contract test**

```powershell
go test ./test/... -run TestSpec -v
```

Expected: cả 3 test PASS. Nếu `TestSpecCoversEveryRPC` fail, đối chiếu với output ở Step 9
và sửa `wantOperations`.

- [ ] **Step 12: Commit**

```powershell
git add .gitignore go.mod go.sum buf.yaml buf.lock buf.gen.yaml proto gen test
git commit -m "feat: proto contract va pipeline codegen proto -> go/grpc/gateway/openapi"
```

---

## Task 2: In-memory store

**Files:**
- Create: `internal/store/memory.go`
- Test: `internal/store/memory_test.go`

**Interfaces:**
- Consumes: không có (thuần Go, không phụ thuộc proto).
- Produces:
  - `type store.User struct { ID, Email, DisplayName string; CreatedAt, UpdatedAt time.Time }`
  - `var store.ErrNotFound, store.ErrEmailExists error`
  - `func store.NewMemory() *store.Memory`
  - `func (*Memory) Create(u User) (User, error)`
  - `func (*Memory) Get(id string) (User, error)`
  - `func (*Memory) Update(u User) (User, error)`
  - `func (*Memory) Delete(id string) error`
  - `func (*Memory) List(filter string, offset, limit int) (items []User, total int)`

- [ ] **Step 1: Viết test thất bại**

`internal/store/memory_test.go`:

```go
package store

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func seed(t *testing.T, m *Memory, id, email, name string, createdAt time.Time) User {
	t.Helper()

	u, err := m.Create(User{
		ID:          id,
		Email:       email,
		DisplayName: name,
		CreatedAt:   createdAt,
		UpdatedAt:   createdAt,
	})
	if err != nil {
		t.Fatalf("Create(%q) loi: %v", id, err)
	}
	return u
}

func TestCreateThenGet(t *testing.T) {
	m := NewMemory()
	now := time.Unix(1000, 0).UTC()

	seed(t, m, "u1", "a@example.com", "Alice", now)

	got, err := m.Get("u1")
	if err != nil {
		t.Fatalf("Get loi: %v", err)
	}
	if got.Email != "a@example.com" || got.DisplayName != "Alice" {
		t.Errorf("Get tra ve %+v, mong doi email a@example.com va ten Alice", got)
	}
}

func TestGetMissingReturnsErrNotFound(t *testing.T) {
	m := NewMemory()

	if _, err := m.Get("khong-ton-tai"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get tra ve %v, mong doi ErrNotFound", err)
	}
}

func TestCreateDuplicateEmailReturnsErrEmailExists(t *testing.T) {
	m := NewMemory()
	now := time.Unix(1000, 0).UTC()
	seed(t, m, "u1", "a@example.com", "Alice", now)

	_, err := m.Create(User{ID: "u2", Email: "A@EXAMPLE.COM", CreatedAt: now})

	if !errors.Is(err, ErrEmailExists) {
		t.Errorf("Create email trung hoa thuong tra ve %v, mong doi ErrEmailExists", err)
	}
}

func TestUpdateMissingReturnsErrNotFound(t *testing.T) {
	m := NewMemory()

	if _, err := m.Update(User{ID: "u1", Email: "a@example.com"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("Update tra ve %v, mong doi ErrNotFound", err)
	}
}

func TestUpdateToEmailOfAnotherUserReturnsErrEmailExists(t *testing.T) {
	m := NewMemory()
	now := time.Unix(1000, 0).UTC()
	seed(t, m, "u1", "a@example.com", "Alice", now)
	seed(t, m, "u2", "b@example.com", "Bob", now)

	_, err := m.Update(User{ID: "u2", Email: "a@example.com", CreatedAt: now})

	if !errors.Is(err, ErrEmailExists) {
		t.Errorf("Update tra ve %v, mong doi ErrEmailExists", err)
	}
}

func TestUpdateKeepingOwnEmailSucceeds(t *testing.T) {
	m := NewMemory()
	now := time.Unix(1000, 0).UTC()
	seed(t, m, "u1", "a@example.com", "Alice", now)

	got, err := m.Update(User{ID: "u1", Email: "a@example.com", DisplayName: "Alice Moi", CreatedAt: now})
	if err != nil {
		t.Fatalf("Update loi: %v", err)
	}
	if got.DisplayName != "Alice Moi" {
		t.Errorf("DisplayName = %q, mong doi %q", got.DisplayName, "Alice Moi")
	}
}

func TestDeleteRemovesUser(t *testing.T) {
	m := NewMemory()
	seed(t, m, "u1", "a@example.com", "Alice", time.Unix(1000, 0).UTC())

	if err := m.Delete("u1"); err != nil {
		t.Fatalf("Delete loi: %v", err)
	}
	if _, err := m.Get("u1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("sau Delete, Get tra ve %v, mong doi ErrNotFound", err)
	}
	if err := m.Delete("u1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete lan hai tra ve %v, mong doi ErrNotFound", err)
	}
}

func TestListSortsByCreatedAtThenID(t *testing.T) {
	m := NewMemory()
	base := time.Unix(1000, 0).UTC()
	seed(t, m, "u3", "c@example.com", "Carol", base.Add(2*time.Second))
	seed(t, m, "u1", "a@example.com", "Alice", base)
	seed(t, m, "u2", "b@example.com", "Bob", base.Add(time.Second))

	items, total := m.List("", 0, 10)

	if total != 3 {
		t.Fatalf("total = %d, mong doi 3", total)
	}
	wantOrder := []string{"u1", "u2", "u3"}
	for i, want := range wantOrder {
		if items[i].ID != want {
			t.Errorf("items[%d].ID = %q, mong doi %q", i, items[i].ID, want)
		}
	}
}

func TestListFilterMatchesEmailAndDisplayNameCaseInsensitively(t *testing.T) {
	m := NewMemory()
	base := time.Unix(1000, 0).UTC()
	seed(t, m, "u1", "alice@example.com", "Alice", base)
	seed(t, m, "u2", "bob@example.com", "Bobby", base.Add(time.Second))

	byEmail, total := m.List("ALICE@", 0, 10)
	if total != 1 || byEmail[0].ID != "u1" {
		t.Errorf("loc theo email: total=%d items=%+v, mong doi 1 ket qua u1", total, byEmail)
	}

	byName, total := m.List("bobb", 0, 10)
	if total != 1 || byName[0].ID != "u2" {
		t.Errorf("loc theo display_name: total=%d items=%+v, mong doi 1 ket qua u2", total, byName)
	}
}

func TestListPaginates(t *testing.T) {
	m := NewMemory()
	base := time.Unix(1000, 0).UTC()
	seed(t, m, "u1", "a@example.com", "A", base)
	seed(t, m, "u2", "b@example.com", "B", base.Add(time.Second))
	seed(t, m, "u3", "c@example.com", "C", base.Add(2*time.Second))

	page1, total := m.List("", 0, 2)
	if total != 3 || len(page1) != 2 || page1[0].ID != "u1" || page1[1].ID != "u2" {
		t.Fatalf("trang 1 = %+v (total %d), mong doi u1 va u2", page1, total)
	}

	page2, total := m.List("", 2, 2)
	if total != 3 || len(page2) != 1 || page2[0].ID != "u3" {
		t.Fatalf("trang 2 = %+v (total %d), mong doi u3", page2, total)
	}

	beyond, total := m.List("", 99, 2)
	if total != 3 || len(beyond) != 0 {
		t.Errorf("offset vuot qua = %+v (total %d), mong doi rong", beyond, total)
	}
}

func TestConcurrentAccessIsSafe(t *testing.T) {
	m := NewMemory()
	now := time.Unix(1000, 0).UTC()

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			id := "u" + string(rune('a'+i%26)) + string(rune('a'+i/26))
			_, _ = m.Create(User{ID: id, Email: id + "@example.com", CreatedAt: now})
			_, _ = m.Get(id)
			_, _ = m.List("", 0, 10)
		}(i)
	}
	wg.Wait()
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

```powershell
go test ./internal/store/... -v
```

Expected: FAIL, biên dịch lỗi vì `NewMemory`, `User`, `ErrNotFound` chưa tồn tại.

- [ ] **Step 3: Viết implementation**

`internal/store/memory.go`:

```go
// Package store cung cap luu tru in-memory cho user.
// Package nay khong biet gi ve protobuf hay gRPC.
package store

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound    = errors.New("store: user not found")
	ErrEmailExists = errors.New("store: email already exists")
)

type User struct {
	ID          string
	Email       string
	DisplayName string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Memory struct {
	mu    sync.RWMutex
	users map[string]User
}

func NewMemory() *Memory {
	return &Memory{users: make(map[string]User)}
}

func (m *Memory) Create(u User) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.users {
		if strings.EqualFold(existing.Email, u.Email) {
			return User{}, ErrEmailExists
		}
	}

	m.users[u.ID] = u
	return u, nil
}

func (m *Memory) Get(id string) (User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	u, ok := m.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (m *Memory) Update(u User) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.users[u.ID]; !ok {
		return User{}, ErrNotFound
	}
	for id, existing := range m.users {
		if id != u.ID && strings.EqualFold(existing.Email, u.Email) {
			return User{}, ErrEmailExists
		}
	}

	m.users[u.ID] = u
	return u, nil
}

func (m *Memory) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.users[id]; !ok {
		return ErrNotFound
	}

	delete(m.users, id)
	return nil
}

// List tra ve cac user khop filter, sap xep theo CreatedAt roi ID, cat theo offset/limit.
// total la tong so user khop filter truoc khi cat, dung de tinh next_page_token.
func (m *Memory) List(filter string, offset, limit int) ([]User, int) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	needle := strings.ToLower(filter)
	matched := make([]User, 0, len(m.users))
	for _, u := range m.users {
		if needle == "" ||
			strings.Contains(strings.ToLower(u.Email), needle) ||
			strings.Contains(strings.ToLower(u.DisplayName), needle) {
			matched = append(matched, u)
		}
	}

	sort.Slice(matched, func(i, j int) bool {
		if matched[i].CreatedAt.Equal(matched[j].CreatedAt) {
			return matched[i].ID < matched[j].ID
		}
		return matched[i].CreatedAt.Before(matched[j].CreatedAt)
	})

	total := len(matched)
	if offset >= total {
		return nil, total
	}

	end := offset + limit
	if end > total {
		end = total
	}
	return matched[offset:end], total
}
```

- [ ] **Step 4: Chạy test, gồm cả race detector**

```powershell
go test ./internal/store/... -race -v
```

Expected: toàn bộ PASS, không có race warning.

- [ ] **Step 5: Commit**

```powershell
git add internal/store
git commit -m "feat: in-memory user store voi filter va phan trang"
```

---

## Task 3: Service layer implement UserServiceServer

**Files:**
- Create: `internal/service/convert.go`
- Create: `internal/service/user.go`
- Test: `internal/service/user_test.go`

**Interfaces:**
- Consumes: `userv1.*` (Task 1), `store.*` (Task 2).
- Produces:
  - `func service.NewUserService(st *store.Memory) *service.UserService`
  - `*service.UserService` thoả mãn `userv1.UserServiceServer`
  - Field nội bộ `now func() time.Time` và `newID func() string` để test ghi đè
    (test nằm cùng package nên truy cập được).

- [ ] **Step 1: Viết test thất bại**

`internal/service/user_test.go`:

```go
package service

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	userv1 "go-restapi-protobuf/gen/user/v1"
	"go-restapi-protobuf/internal/store"
)

// newTestService tra ve service voi dong ho va bo sinh id tat dinh, de assert chinh xac.
func newTestService() *UserService {
	s := NewUserService(store.NewMemory())

	fixed := time.Unix(1700000000, 0).UTC()
	s.now = func() time.Time { return fixed }

	counter := 0
	s.newID = func() string {
		counter++
		return "id-" + string(rune('0'+counter))
	}
	return s
}

func mustCreate(t *testing.T, s *UserService, email, name string) *userv1.User {
	t.Helper()

	u, err := s.CreateUser(context.Background(), &userv1.CreateUserRequest{
		User: &userv1.User{Email: email, DisplayName: name},
	})
	if err != nil {
		t.Fatalf("CreateUser(%q) loi: %v", email, err)
	}
	return u
}

func assertCode(t *testing.T, err error, want codes.Code) {
	t.Helper()

	if got := status.Code(err); got != want {
		t.Errorf("code = %v (err %v), mong doi %v", got, err, want)
	}
}

func TestCreateUserAssignsIDAndTimestamps(t *testing.T) {
	s := newTestService()

	got := mustCreate(t, s, "alice@example.com", "Alice")

	if got.GetId() != "id-1" {
		t.Errorf("id = %q, mong doi id-1", got.GetId())
	}
	if got.GetCreatedAt() == nil || got.GetUpdatedAt() == nil {
		t.Errorf("created_at/updated_at khong duoc rong: %+v", got)
	}
	if got.GetCreatedAt().AsTime() != time.Unix(1700000000, 0).UTC() {
		t.Errorf("created_at = %v, mong doi dong ho tat dinh", got.GetCreatedAt().AsTime())
	}
}

func TestCreateUserRejectsMissingAndInvalidEmail(t *testing.T) {
	s := newTestService()
	ctx := context.Background()

	_, err := s.CreateUser(ctx, &userv1.CreateUserRequest{User: &userv1.User{DisplayName: "No Email"}})
	assertCode(t, err, codes.InvalidArgument)

	_, err = s.CreateUser(ctx, &userv1.CreateUserRequest{User: &userv1.User{Email: "khong-phai-email"}})
	assertCode(t, err, codes.InvalidArgument)

	_, err = s.CreateUser(ctx, &userv1.CreateUserRequest{})
	assertCode(t, err, codes.InvalidArgument)
}

func TestCreateUserRejectsDuplicateEmail(t *testing.T) {
	s := newTestService()
	mustCreate(t, s, "alice@example.com", "Alice")

	_, err := s.CreateUser(context.Background(), &userv1.CreateUserRequest{
		User: &userv1.User{Email: "alice@example.com", DisplayName: "Alice 2"},
	})

	assertCode(t, err, codes.AlreadyExists)
}

func TestGetUserMissingReturnsNotFound(t *testing.T) {
	s := newTestService()

	_, err := s.GetUser(context.Background(), &userv1.GetUserRequest{Id: "khong-ton-tai"})

	assertCode(t, err, codes.NotFound)
}

func TestListUsersAppliesFilterAndPaging(t *testing.T) {
	s := newTestService()
	mustCreate(t, s, "alice@example.com", "Alice")
	mustCreate(t, s, "bob@example.com", "Bob")
	mustCreate(t, s, "carol@example.com", "Carol")

	page1, err := s.ListUsers(context.Background(), &userv1.ListUsersRequest{PageSize: 2})
	if err != nil {
		t.Fatalf("ListUsers loi: %v", err)
	}
	if len(page1.GetUsers()) != 2 {
		t.Fatalf("trang 1 co %d user, mong doi 2", len(page1.GetUsers()))
	}
	if page1.GetNextPageToken() != "2" {
		t.Errorf("next_page_token = %q, mong doi \"2\"", page1.GetNextPageToken())
	}

	page2, err := s.ListUsers(context.Background(), &userv1.ListUsersRequest{
		PageSize:  2,
		PageToken: page1.GetNextPageToken(),
	})
	if err != nil {
		t.Fatalf("ListUsers trang 2 loi: %v", err)
	}
	if len(page2.GetUsers()) != 1 {
		t.Errorf("trang 2 co %d user, mong doi 1", len(page2.GetUsers()))
	}
	if page2.GetNextPageToken() != "" {
		t.Errorf("next_page_token trang cuoi = %q, mong doi rong", page2.GetNextPageToken())
	}

	filtered, err := s.ListUsers(context.Background(), &userv1.ListUsersRequest{Filter: "bob"})
	if err != nil {
		t.Fatalf("ListUsers co filter loi: %v", err)
	}
	if len(filtered.GetUsers()) != 1 || filtered.GetUsers()[0].GetEmail() != "bob@example.com" {
		t.Errorf("filter tra ve %+v, mong doi mot user bob@example.com", filtered.GetUsers())
	}
}

func TestListUsersRejectsBadPageToken(t *testing.T) {
	s := newTestService()

	_, err := s.ListUsers(context.Background(), &userv1.ListUsersRequest{PageToken: "khong-phai-so"})

	assertCode(t, err, codes.InvalidArgument)
}

func TestUpdateUserWithMaskChangesOnlyListedFields(t *testing.T) {
	s := newTestService()
	created := mustCreate(t, s, "alice@example.com", "Alice")

	got, err := s.UpdateUser(context.Background(), &userv1.UpdateUserRequest{
		User:       &userv1.User{Id: created.GetId(), Email: "bo-qua@example.com", DisplayName: "Alice Moi"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
	})
	if err != nil {
		t.Fatalf("UpdateUser loi: %v", err)
	}

	if got.GetDisplayName() != "Alice Moi" {
		t.Errorf("display_name = %q, mong doi %q", got.GetDisplayName(), "Alice Moi")
	}
	if got.GetEmail() != "alice@example.com" {
		t.Errorf("email = %q, mask khong chua email nen phai giu nguyen", got.GetEmail())
	}
}

func TestUpdateUserWithEmptyMaskUpdatesAllMutableFields(t *testing.T) {
	s := newTestService()
	created := mustCreate(t, s, "alice@example.com", "Alice")

	got, err := s.UpdateUser(context.Background(), &userv1.UpdateUserRequest{
		User: &userv1.User{Id: created.GetId(), Email: "alice2@example.com", DisplayName: "Alice Moi"},
	})
	if err != nil {
		t.Fatalf("UpdateUser loi: %v", err)
	}

	if got.GetEmail() != "alice2@example.com" || got.GetDisplayName() != "Alice Moi" {
		t.Errorf("mask rong phai cap nhat ca hai field, nhan duoc %+v", got)
	}
}

func TestUpdateUserRejectsUnknownMaskPath(t *testing.T) {
	s := newTestService()
	created := mustCreate(t, s, "alice@example.com", "Alice")

	_, err := s.UpdateUser(context.Background(), &userv1.UpdateUserRequest{
		User:       &userv1.User{Id: created.GetId()},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"created_at"}},
	})

	assertCode(t, err, codes.InvalidArgument)
}

func TestUpdateUserMissingIDReturnsInvalidArgument(t *testing.T) {
	s := newTestService()

	_, err := s.UpdateUser(context.Background(), &userv1.UpdateUserRequest{User: &userv1.User{}})

	assertCode(t, err, codes.InvalidArgument)
}

func TestUpdateUserMissingUserReturnsNotFound(t *testing.T) {
	s := newTestService()

	_, err := s.UpdateUser(context.Background(), &userv1.UpdateUserRequest{
		User: &userv1.User{Id: "khong-ton-tai", DisplayName: "X"},
	})

	assertCode(t, err, codes.NotFound)
}

func TestDeleteUser(t *testing.T) {
	s := newTestService()
	created := mustCreate(t, s, "alice@example.com", "Alice")
	ctx := context.Background()

	if _, err := s.DeleteUser(ctx, &userv1.DeleteUserRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("DeleteUser loi: %v", err)
	}

	_, err := s.GetUser(ctx, &userv1.GetUserRequest{Id: created.GetId()})
	assertCode(t, err, codes.NotFound)

	_, err = s.DeleteUser(ctx, &userv1.DeleteUserRequest{Id: created.GetId()})
	assertCode(t, err, codes.NotFound)
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

```powershell
go test ./internal/service/... -v
```

Expected: FAIL, biên dịch lỗi vì `NewUserService` chưa tồn tại.

- [ ] **Step 3: Viết bộ chuyển đổi**

```powershell
go get github.com/google/uuid@v1.6.0
```

`internal/service/convert.go`:

```go
package service

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	userv1 "go-restapi-protobuf/gen/user/v1"
	"go-restapi-protobuf/internal/store"
)

func toProto(u store.User) *userv1.User {
	return &userv1.User{
		Id:          u.ID,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		CreatedAt:   timestamppb.New(u.CreatedAt),
		UpdatedAt:   timestamppb.New(u.UpdatedAt),
	}
}
```

- [ ] **Step 4: Viết service**

`internal/service/user.go`:

```go
// Package service chua toan bo business logic.
//
// Gateway chay in-process nen gRPC interceptor KHONG thay request den tu REST.
// Vi vay moi validation va authorization phai dat o day, khong dat o interceptor.
package service

import (
	"context"
	"errors"
	"net/mail"
	"strconv"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	userv1 "go-restapi-protobuf/gen/user/v1"
	"go-restapi-protobuf/internal/store"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

type UserService struct {
	userv1.UnimplementedUserServiceServer

	store *store.Memory
	now   func() time.Time
	newID func() string
}

func NewUserService(st *store.Memory) *UserService {
	return &UserService{
		store: st,
		now:   func() time.Time { return time.Now().UTC() },
		newID: uuid.NewString,
	}
}

func (s *UserService) CreateUser(ctx context.Context, req *userv1.CreateUserRequest) (*userv1.User, error) {
	in := req.GetUser()
	if in == nil {
		return nil, status.Error(codes.InvalidArgument, "user is required")
	}
	if err := validateEmail(in.GetEmail()); err != nil {
		return nil, err
	}

	now := s.now()
	created, err := s.store.Create(store.User{
		ID:          s.newID(),
		Email:       in.GetEmail(),
		DisplayName: in.GetDisplayName(),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return nil, toStatusError(err)
	}

	return toProto(created), nil
}

func (s *UserService) GetUser(ctx context.Context, req *userv1.GetUserRequest) (*userv1.User, error) {
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	found, err := s.store.Get(req.GetId())
	if err != nil {
		return nil, toStatusError(err)
	}

	return toProto(found), nil
}

func (s *UserService) ListUsers(ctx context.Context, req *userv1.ListUsersRequest) (*userv1.ListUsersResponse, error) {
	size := int(req.GetPageSize())
	switch {
	case size <= 0:
		size = defaultPageSize
	case size > maxPageSize:
		size = maxPageSize
	}

	offset := 0
	if token := req.GetPageToken(); token != "" {
		parsed, err := strconv.Atoi(token)
		if err != nil || parsed < 0 {
			return nil, status.Errorf(codes.InvalidArgument, "invalid page_token: %q", token)
		}
		offset = parsed
	}

	items, total := s.store.List(req.GetFilter(), offset, size)

	resp := &userv1.ListUsersResponse{Users: make([]*userv1.User, 0, len(items))}
	for _, u := range items {
		resp.Users = append(resp.Users, toProto(u))
	}
	if offset+len(items) < total {
		resp.NextPageToken = strconv.Itoa(offset + len(items))
	}

	return resp, nil
}

func (s *UserService) UpdateUser(ctx context.Context, req *userv1.UpdateUserRequest) (*userv1.User, error) {
	in := req.GetUser()
	if in.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user.id is required")
	}

	existing, err := s.store.Get(in.GetId())
	if err != nil {
		return nil, toStatusError(err)
	}

	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		paths = []string{"email", "display_name"}
	}
	for _, path := range paths {
		switch path {
		case "email":
			if err := validateEmail(in.GetEmail()); err != nil {
				return nil, err
			}
			existing.Email = in.GetEmail()
		case "display_name":
			existing.DisplayName = in.GetDisplayName()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "invalid update_mask path: %q", path)
		}
	}
	existing.UpdatedAt = s.now()

	updated, err := s.store.Update(existing)
	if err != nil {
		return nil, toStatusError(err)
	}

	return toProto(updated), nil
}

func (s *UserService) DeleteUser(ctx context.Context, req *userv1.DeleteUserRequest) (*emptypb.Empty, error) {
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	if err := s.store.Delete(req.GetId()); err != nil {
		return nil, toStatusError(err)
	}

	return &emptypb.Empty{}, nil
}

func validateEmail(email string) error {
	if email == "" {
		return status.Error(codes.InvalidArgument, "email is required")
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return status.Errorf(codes.InvalidArgument, "email is not a valid address: %q", email)
	}
	return nil
}

func toStatusError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return status.Error(codes.NotFound, "user not found")
	case errors.Is(err, store.ErrEmailExists):
		return status.Error(codes.AlreadyExists, "email already exists")
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
```

- [ ] **Step 5: Chạy test**

```powershell
go test ./internal/... -race -v
```

Expected: toàn bộ PASS.

- [ ] **Step 6: Commit**

```powershell
git add go.mod go.sum internal/service
git commit -m "feat: service layer implement UserServiceServer voi validation va anh xa loi"
```

---

## Task 4: gRPC server

**Files:**
- Create: `internal/grpcserver/server.go`
- Test: `internal/grpcserver/server_test.go`

**Interfaces:**
- Consumes: `userv1.UserServiceServer` (Task 1), `service.NewUserService` (Task 3).
- Produces: `func grpcserver.New(svc userv1.UserServiceServer) *grpc.Server` — server đã
  đăng ký `UserService` và đã gắn interceptor recovery + logging.

- [ ] **Step 1: Viết test thất bại**

`internal/grpcserver/server_test.go`:

```go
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
```

- [ ] **Step 2: Chạy test để xác nhận fail**

```powershell
go test ./internal/grpcserver/... -v
```

Expected: FAIL, `grpcserver.New` chưa tồn tại.

- [ ] **Step 3: Viết implementation**

`internal/grpcserver/server.go`:

```go
// Package grpcserver dung gRPC server cho UserService.
//
// Luu y: interceptor o day CHI chay cho request den bang gRPC. Gateway chay in-process
// nen request REST khong di qua day. Khong dat authorization o interceptor.
package grpcserver

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	userv1 "go-restapi-protobuf/gen/user/v1"
)

func New(svc userv1.UserServiceServer) *grpc.Server {
	srv := grpc.NewServer(
		grpc.ChainUnaryInterceptor(recoveryInterceptor, loggingInterceptor),
	)
	userv1.RegisterUserServiceServer(srv, svc)

	return srv
}

func loggingInterceptor(
	ctx context.Context,
	req any,
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (any, error) {
	start := time.Now()
	resp, err := handler(ctx, req)

	slog.Info("grpc request",
		"method", info.FullMethod,
		"code", status.Code(err).String(),
		"duration", time.Since(start).String(),
	)
	return resp, err
}

func recoveryInterceptor(
	ctx context.Context,
	req any,
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (resp any, err error) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("grpc panic",
				"method", info.FullMethod,
				"panic", r,
				"stack", string(debug.Stack()),
			)
			err = status.Error(codes.Internal, "internal error")
		}
	}()

	return handler(ctx, req)
}
```

- [ ] **Step 4: Chạy test**

```powershell
go test ./internal/grpcserver/... -race -v
```

Expected: cả hai test PASS.

- [ ] **Step 5: Commit**

```powershell
git add go.mod go.sum internal/grpcserver
git commit -m "feat: grpc server voi interceptor logging va recovery"
```

---

## Task 5: HTTP server Gin với gateway in-process

**Files:**
- Create: `internal/httpserver/server.go`
- Test: `internal/httpserver/server_test.go`

**Interfaces:**
- Consumes: `userv1.RegisterUserServiceHandlerServer` (Task 1), `service.NewUserService` (Task 3).
- Produces: `func httpserver.New(svc userv1.UserServiceServer) (*gin.Engine, error)` — engine
  đã có `/healthz` và mount toàn bộ `/v1/*`. (Route `/docs` và `/openapi.yaml` được Task 6
  thêm vào qua hàm `registerDocs` gọi bên trong `New`.)

- [ ] **Step 1: Viết test thất bại**

`internal/httpserver/server_test.go`:

```go
package httpserver_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-restapi-protobuf/internal/httpserver"
	"go-restapi-protobuf/internal/service"
	"go-restapi-protobuf/internal/store"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	engine, err := httpserver.New(service.NewUserService(store.NewMemory()))
	if err != nil {
		t.Fatalf("httpserver.New loi: %v", err)
	}

	srv := httptest.NewServer(engine)
	t.Cleanup(srv.Close)

	return srv
}

func TestHealthz(t *testing.T) {
	srv := newTestServer(t)

	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz loi: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, mong doi 200", resp.StatusCode)
	}
}

func TestGatewayIsMounted(t *testing.T) {
	srv := newTestServer(t)

	resp, err := http.Post(srv.URL+"/v1/users", "application/json",
		strings.NewReader(`{"email":"alice@example.com","display_name":"Alice"}`))
	if err != nil {
		t.Fatalf("POST /v1/users loi: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, mong doi 200", resp.StatusCode)
	}

	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("response khong phai JSON: %v", err)
	}
	if body["id"] == "" || body["id"] == nil {
		t.Errorf("response thieu id: %v", body)
	}
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

```powershell
go test ./internal/httpserver/... -v
```

Expected: FAIL, `httpserver.New` chưa tồn tại.

- [ ] **Step 3: Viết implementation**

```powershell
go get github.com/gin-gonic/gin@v1.12.0
go get github.com/grpc-ecosystem/grpc-gateway/v2@v2.30.0
```

`internal/httpserver/server.go`:

```go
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
```

- [ ] **Step 4: Tạo stub registerDocs để biên dịch được**

Task 6 Step 5 sẽ thay bằng bản đầy đủ. Tạo `internal/httpserver/docs.go`:

```go
package httpserver

import "github.com/gin-gonic/gin"

func registerDocs(engine *gin.Engine) {}
```

- [ ] **Step 5: Chạy test**

```powershell
go test ./internal/httpserver/... -race -v
```

Expected: cả hai test PASS.

- [ ] **Step 6: Commit**

```powershell
git add go.mod go.sum internal/httpserver
git commit -m "feat: gin engine mount grpc-gateway in-process"
```

---

## Task 6: Endpoint tài liệu OpenAPI

**Files:**
- Create: `gen/openapi/embed.go`
- Modify: `internal/httpserver/docs.go` (thay stub từ Task 5)
- Test: `internal/httpserver/docs_test.go`

**Interfaces:**
- Consumes: `gen/openapi/openapi.yaml` (Task 1), `registerDocs` được `httpserver.New` gọi (Task 5).
- Produces: `var openapi.Spec []byte` trong package `go-restapi-protobuf/gen/openapi`;
  route `GET /openapi.yaml` và `GET /docs`.

- [ ] **Step 1: Viết test thất bại**

`internal/httpserver/docs_test.go`:

```go
package httpserver_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestServesOpenAPISpec(t *testing.T) {
	srv := newTestServer(t)

	resp, err := http.Get(srv.URL + "/openapi.yaml")
	if err != nil {
		t.Fatalf("GET /openapi.yaml loi: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, mong doi 200", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("doc body loi: %v", err)
	}
	if !strings.Contains(string(body), "openapi: 3") {
		t.Errorf("body khong giong OpenAPI 3 spec, 80 ky tu dau: %q", firstN(string(body), 80))
	}
}

func TestServesDocsPage(t *testing.T) {
	srv := newTestServer(t)

	resp, err := http.Get(srv.URL + "/docs")
	if err != nil {
		t.Fatalf("GET /docs loi: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, mong doi 200", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("doc body loi: %v", err)
	}
	if !strings.Contains(string(body), "/openapi.yaml") {
		t.Error("trang docs phai tro toi /openapi.yaml")
	}
}

func firstN(s string, n int) string {
	if len(s) < n {
		return s
	}
	return s[:n]
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

```powershell
go test ./internal/httpserver/... -run "TestServes" -v
```

Expected: FAIL với status 404 — `registerDocs` hiện là stub rỗng.

- [ ] **Step 3: Nhúng spec vào binary**

`gen/openapi/embed.go` — đây là file viết tay duy nhất trong `gen/`, `buf.gen.yaml` không
bật `clean` nên nó không bị xoá khi generate lại:

```go
// Package openapi nhung OpenAPI spec sinh ra vao binary.
package openapi

import _ "embed"

//go:embed openapi.yaml
var Spec []byte
```

- [ ] **Step 4: Pin version Scalar và tính Subresource Integrity hash**

Không nạp script CDN ở dạng không pin version và không có SRI — nếu CDN bị chiếm quyền,
script tuỳ ý sẽ chạy trong trang docs. Chốt một version cụ thể rồi tính hash của chính file đó:

```powershell
$scalarVersion = "1.25.0"
$scalarURL = "https://cdn.jsdelivr.net/npm/@scalar/api-reference@$scalarVersion/dist/browser/standalone.min.js"
$bytes = (Invoke-WebRequest -Uri $scalarURL -UseBasicParsing).Content
$sha = [System.Security.Cryptography.SHA384]::Create().ComputeHash($bytes)
"sha384-" + [Convert]::ToBase64String($sha)
```

Ghi lại chuỗi `sha384-...` in ra và dùng làm giá trị `integrity` ở Step 5. Nếu version
`1.25.0` không tồn tại trên CDN (404), chọn version mới nhất mà CDN trả về rồi tính lại hash
cho đúng version đó.

- [ ] **Step 5: Viết registerDocs đầy đủ**

Thay toàn bộ nội dung `internal/httpserver/docs.go`, thay `PLACEHOLDER_SRI_HASH` bằng chuỗi
hash lấy ở Step 4 (đây là giá trị duy nhất phải điền từ output thực tế, vì hash phụ thuộc
version chốt được):

```go
package httpserver

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"go-restapi-protobuf/gen/openapi"
)

// docsPage tai Scalar tu CDN, pin version va kiem tra bang Subresource Integrity.
// Neu may khong co mang, van doc duoc spec tho tai /openapi.yaml.
const docsPage = `<!doctype html>
<html>
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>User API</title>
  </head>
  <body>
    <script id="api-reference" data-url="/openapi.yaml"></script>
    <script
      src="https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.25.0/dist/browser/standalone.min.js"
      integrity="PLACEHOLDER_SRI_HASH"
      crossorigin="anonymous"
    ></script>
  </body>
</html>
`

func registerDocs(engine *gin.Engine) {
	engine.GET("/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml; charset=utf-8", openapi.Spec)
	})
	engine.GET("/docs", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(docsPage))
	})
}
```

- [ ] **Step 6: Chạy test**

```powershell
go test ./internal/httpserver/... -race -v
```

Expected: toàn bộ 4 test trong package PASS.

- [ ] **Step 7: Commit**

```powershell
git add gen/openapi/embed.go internal/httpserver/docs.go internal/httpserver/docs_test.go
git commit -m "feat: phuc vu openapi spec va trang docs voi SRI"
```

---

## Task 7: Entrypoint và graceful shutdown

**Files:**
- Create: `cmd/server/main.go`

**Interfaces:**
- Consumes: `store.NewMemory` (Task 2), `service.NewUserService` (Task 3),
  `grpcserver.New` (Task 4), `httpserver.New` (Task 5).
- Produces: binary `cmd/server` với flag `-http` (mặc định `:8080`) và `-grpc` (mặc định `:9090`).

- [ ] **Step 1: Viết main.go**

```powershell
go get golang.org/x/sync@latest
```

`cmd/server/main.go`:

```go
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"go-restapi-protobuf/internal/grpcserver"
	"go-restapi-protobuf/internal/httpserver"
	"go-restapi-protobuf/internal/service"
	"go-restapi-protobuf/internal/store"
)

const shutdownTimeout = 10 * time.Second

func main() {
	httpAddr := flag.String("http", ":8080", "dia chi lang nghe cho REST/HTTP")
	grpcAddr := flag.String("grpc", ":9090", "dia chi lang nghe cho gRPC")
	flag.Parse()

	if err := run(*httpAddr, *grpcAddr); err != nil {
		slog.Error("server dung voi loi", "err", err)
		os.Exit(1)
	}
}

func run(httpAddr, grpcAddr string) error {
	// Mot instance service duy nhat phuc vu ca hai giao thuc.
	svc := service.NewUserService(store.NewMemory())

	engine, err := httpserver.New(svc)
	if err != nil {
		return err
	}
	httpSrv := &http.Server{Addr: httpAddr, Handler: engine}
	grpcSrv := grpcserver.New(svc)

	lis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	group, groupCtx := errgroup.WithContext(ctx)

	group.Go(func() error {
		slog.Info("http dang lang nghe", "addr", httpAddr, "docs", "http://localhost"+httpAddr+"/docs")
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})

	group.Go(func() error {
		slog.Info("grpc dang lang nghe", "addr", grpcAddr)
		return grpcSrv.Serve(lis)
	})

	group.Go(func() error {
		<-groupCtx.Done()
		slog.Info("dang tat server")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			slog.Error("http shutdown loi", "err", err)
		}
		grpcSrv.GracefulStop()

		return nil
	})

	return group.Wait()
}
```

- [ ] **Step 2: Build**

```powershell
go build ./...
go vet ./...
```

Expected: không lỗi.

- [ ] **Step 3: Chạy thật và kiểm chứng bằng tay**

Mở một terminal chạy server:

```powershell
go run ./cmd/server
```

Terminal thứ hai:

```powershell
curl.exe -s http://localhost:8080/healthz
curl.exe -s -X POST http://localhost:8080/v1/users -H "Content-Type: application/json" -d '{\"email\":\"alice@example.com\",\"display_name\":\"Alice\"}'
curl.exe -s http://localhost:8080/v1/users
```

Expected: `/healthz` trả `{"status":"ok"}`; POST trả JSON có `id`, `created_at`, và tên field
dạng `snake_case`; GET trả `{"users":[...],"next_page_token":""}` (có `next_page_token` rỗng
chứng tỏ `EmitUnpopulated` đang hoạt động).

Nhấn `Ctrl+C` ở terminal thứ nhất. Expected: log `dang tat server` rồi thoát sạch, không treo.

- [ ] **Step 4: Commit**

```powershell
git add go.mod go.sum cmd
git commit -m "feat: entrypoint chay song song grpc va http voi graceful shutdown"
```

---

## Task 8: Integration test cho toàn bộ HTTP mapping

Task này khoá chặt hành vi mà spec mô tả ở mục 4, 5 và 6 — mỗi kiểu ánh xạ HTTP có ít nhất
một test chạy qua HTTP thật.

**Files:**
- Create: `test/rest_integration_test.go`

**Interfaces:**
- Consumes: `httpserver.New` (Task 5), `service.NewUserService` (Task 3), `store.NewMemory` (Task 2).
- Produces: không có (test lá).

- [ ] **Step 1: Viết test thất bại**

`test/rest_integration_test.go`:

```go
package test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-restapi-protobuf/internal/httpserver"
	"go-restapi-protobuf/internal/service"
	"go-restapi-protobuf/internal/store"
)

func newRESTServer(t *testing.T) *httptest.Server {
	t.Helper()

	engine, err := httpserver.New(service.NewUserService(store.NewMemory()))
	if err != nil {
		t.Fatalf("httpserver.New loi: %v", err)
	}

	srv := httptest.NewServer(engine)
	t.Cleanup(srv.Close)

	return srv
}

// do gui request va giai ma JSON tra ve. body rong thi bo qua.
func do(t *testing.T, method, url, body string) (int, map[string]any, string) {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}

	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("tao request loi: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s loi: %v", method, url, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("doc body loi: %v", err)
	}

	decoded := map[string]any{}
	_ = json.Unmarshal(raw, &decoded)

	return resp.StatusCode, decoded, string(raw)
}

func createUser(t *testing.T, srv *httptest.Server, email, name string) map[string]any {
	t.Helper()

	status, body, raw := do(t, http.MethodPost, srv.URL+"/v1/users",
		`{"email":"`+email+`","display_name":"`+name+`"}`)
	if status != http.StatusOK {
		t.Fatalf("POST /v1/users status = %d, body %s", status, raw)
	}
	return body
}

// POST /v1/users voi body: "user" — body JSON anh xa vao field long.
func TestCreateUserMapsBodyToNestedField(t *testing.T) {
	srv := newRESTServer(t)

	body := createUser(t, srv, "alice@example.com", "Alice")

	if body["id"] == nil || body["id"] == "" {
		t.Errorf("thieu id trong response: %v", body)
	}
	if body["email"] != "alice@example.com" {
		t.Errorf("email = %v, mong doi alice@example.com", body["email"])
	}
	if body["created_at"] == nil {
		t.Errorf("thieu created_at: %v", body)
	}
}

// JSON phai dung snake_case va emit ca field zero.
func TestJSONUsesProtoNamesAndEmitsZeroValues(t *testing.T) {
	srv := newRESTServer(t)
	createUser(t, srv, "alice@example.com", "Alice")

	_, body, raw := do(t, http.MethodGet, srv.URL+"/v1/users", "")

	if strings.Contains(raw, "displayName") {
		t.Errorf("response dung camelCase, mong doi snake_case: %s", raw)
	}
	if _, ok := body["next_page_token"]; !ok {
		t.Errorf("thieu next_page_token, EmitUnpopulated chua bat: %s", raw)
	}
}

// GET /v1/users/{id} — path parameter.
func TestGetUserUsesPathParameter(t *testing.T) {
	srv := newRESTServer(t)
	created := createUser(t, srv, "alice@example.com", "Alice")
	id, _ := created["id"].(string)

	status, body, raw := do(t, http.MethodGet, srv.URL+"/v1/users/"+id, "")

	if status != http.StatusOK {
		t.Fatalf("status = %d, body %s", status, raw)
	}
	if body["email"] != "alice@example.com" {
		t.Errorf("email = %v, mong doi alice@example.com", body["email"])
	}
}

// NotFound cua gRPC phai thanh HTTP 404.
func TestGetMissingUserReturns404(t *testing.T) {
	srv := newRESTServer(t)

	status, body, raw := do(t, http.MethodGet, srv.URL+"/v1/users/khong-ton-tai", "")

	if status != http.StatusNotFound {
		t.Fatalf("status = %d, mong doi 404, body %s", status, raw)
	}
	if code, ok := body["code"].(float64); !ok || int(code) != 5 {
		t.Errorf("body thieu code 5 (NOT_FOUND): %s", raw)
	}
}

// InvalidArgument thanh 400, AlreadyExists thanh 409.
func TestErrorCodeMapping(t *testing.T) {
	srv := newRESTServer(t)
	createUser(t, srv, "alice@example.com", "Alice")

	status, _, raw := do(t, http.MethodPost, srv.URL+"/v1/users", `{"email":"khong-phai-email"}`)
	if status != http.StatusBadRequest {
		t.Errorf("email sai dinh dang: status = %d, mong doi 400, body %s", status, raw)
	}

	status, _, raw = do(t, http.MethodPost, srv.URL+"/v1/users",
		`{"email":"alice@example.com","display_name":"Alice 2"}`)
	if status != http.StatusConflict {
		t.Errorf("email trung: status = %d, mong doi 409, body %s", status, raw)
	}
}

// GET /v1/users — cac field khong nam trong path tro thanh query parameter.
func TestListUsersReadsQueryParameters(t *testing.T) {
	srv := newRESTServer(t)
	createUser(t, srv, "alice@example.com", "Alice")
	createUser(t, srv, "bob@example.com", "Bob")
	createUser(t, srv, "carol@example.com", "Carol")

	_, body, raw := do(t, http.MethodGet, srv.URL+"/v1/users?page_size=2", "")

	users, ok := body["users"].([]any)
	if !ok || len(users) != 2 {
		t.Fatalf("page_size=2 tra ve %v, mong doi 2 user, body %s", body["users"], raw)
	}
	if body["next_page_token"] != "2" {
		t.Errorf("next_page_token = %v, mong doi \"2\"", body["next_page_token"])
	}

	_, filtered, raw := do(t, http.MethodGet, srv.URL+"/v1/users?filter=bob", "")
	filteredUsers, ok := filtered["users"].([]any)
	if !ok || len(filteredUsers) != 1 {
		t.Fatalf("filter=bob tra ve %v, mong doi 1 user, body %s", filtered["users"], raw)
	}
}

// PATCH /v1/users/{user.id} voi update_mask qua query parameter.
func TestUpdateUserWithFieldMask(t *testing.T) {
	srv := newRESTServer(t)
	created := createUser(t, srv, "alice@example.com", "Alice")
	id, _ := created["id"].(string)

	status, body, raw := do(t, http.MethodPatch,
		srv.URL+"/v1/users/"+id+"?update_mask=display_name",
		`{"email":"bo-qua@example.com","display_name":"Alice Moi"}`)

	if status != http.StatusOK {
		t.Fatalf("status = %d, body %s", status, raw)
	}
	if body["display_name"] != "Alice Moi" {
		t.Errorf("display_name = %v, mong doi \"Alice Moi\"", body["display_name"])
	}
	if body["email"] != "alice@example.com" {
		t.Errorf("email = %v, mask khong chua email nen phai giu nguyen", body["email"])
	}
}

// DELETE /v1/users/{id} tra google.protobuf.Empty.
func TestDeleteUser(t *testing.T) {
	srv := newRESTServer(t)
	created := createUser(t, srv, "alice@example.com", "Alice")
	id, _ := created["id"].(string)

	status, _, raw := do(t, http.MethodDelete, srv.URL+"/v1/users/"+id, "")
	if status != http.StatusOK {
		t.Fatalf("DELETE status = %d, body %s", status, raw)
	}

	status, _, _ = do(t, http.MethodGet, srv.URL+"/v1/users/"+id, "")
	if status != http.StatusNotFound {
		t.Errorf("sau DELETE, GET status = %d, mong doi 404", status)
	}
}
```

- [ ] **Step 2: Chạy test để xác nhận fail hoặc pass**

```powershell
go test ./test/... -run "TestCreateUser|TestJSON|TestGet|TestError|TestList|TestUpdate|TestDelete" -v
```

Vì implementation đã xong ở các task trước, phần lớn test sẽ PASS ngay. Test nào FAIL là
một bug thật — sửa implementation, không sửa test cho vừa.

Điểm rủi ro cao nhất là `TestUpdateUserWithFieldMask`: nếu grpc-gateway không nhận
`update_mask` từ query khi `body: "user"`, gateway có thể tự suy ra mask từ các field có mặt
trong body. Nếu test fail vì `email` bị đổi, kiểm tra lại rằng query param `update_mask`
được truyền đúng tên và rằng service đang đọc `req.GetUpdateMask()`.

- [ ] **Step 3: Chạy toàn bộ test suite**

```powershell
go test ./... -race
```

Expected: toàn bộ PASS.

- [ ] **Step 4: Kiểm chứng lần cuối rằng codegen còn đồng bộ**

```powershell
buf generate
git status --short
```

Expected: `git status` không hiện thay đổi nào trong `gen/` — nghĩa là code đã commit khớp
đúng với proto hiện tại.

- [ ] **Step 5: Commit**

```powershell
git add test
git commit -m "test: integration test cho toan bo anh xa HTTP va quy uoc JSON"
```

---

## Self-Review

**1. Spec coverage**

| Mục spec | Task thực hiện |
|---|---|
| 2.1 gateway in-process | Task 5 Step 3 |
| 2.1 không đặt bảo mật ở interceptor | Task 3 (validation trong service), comment ở Task 4 Step 3 |
| 2.2 Gin mount gateway | Task 5 Step 3 |
| 2.3 toolchain buf + fallback vendor | Task 1 Step 2, 4 |
| 2.4 commit `gen/` | Task 1 Step 12, kiểm chứng ở Task 8 Step 4 |
| 2.5 go_package tường minh | Task 1 Step 5 |
| 3 cấu trúc thư mục | Bảng File Structure |
| 4 proto contract 5 method | Task 1 Step 5 |
| 5 ánh xạ lỗi | Task 3 (`toStatusError`), Task 8 `TestErrorCodeMapping` |
| 6 cấu hình JSON | Task 5 Step 3, Task 8 `TestJSONUsesProtoNamesAndEmitsZeroValues` |
| 7 trang tài liệu | Task 6 |
| 8 vòng đời tiến trình | Task 7 |
| 9 test tầng 1 | Task 2 |
| 9 test tầng 2 | Task 3 |
| 9 test tầng 3 | Task 8 |
| 9 test tầng 4 | Task 1 Step 10 |
| 11 rủi ro | Task 1 Step 2, 4, 7, 8 |

Không có mục nào của spec thiếu task.

**2. Placeholder scan**

Không có "TBD"/"TODO"/"tương tự Task N". Mọi step có code đều kèm code thật.
Stub `registerDocs` ở Task 5 Step 4 là có chủ ý và được thay ở Task 6 Step 5 — đã ghi rõ ở
cả hai nơi. `PLACEHOLDER_SRI_HASH` ở Task 6 Step 5 là giá trị bắt buộc phải điền từ output
của Step 4; nó không phải placeholder bỏ ngỏ mà là hash chỉ tính được lúc chạy.

**3. Type consistency**

- `store.Memory.List(filter string, offset, limit int) ([]User, int)` — khai báo ở Task 2,
  gọi đúng chữ ký ở Task 3 `ListUsers`.
- `store.User` field `ID/Email/DisplayName/CreatedAt/UpdatedAt` — dùng nhất quán ở Task 2 và
  `toProto` của Task 3.
- `service.NewUserService(*store.Memory) *UserService` — dùng nhất quán ở Task 4, 5, 7, 8.
- `grpcserver.New(userv1.UserServiceServer) *grpc.Server` — Task 4 định nghĩa, Task 7 gọi.
- `httpserver.New(userv1.UserServiceServer) (*gin.Engine, error)` — Task 5 định nghĩa,
  Task 6, 7, 8 gọi.
- `registerDocs(*gin.Engine)` — Task 5 stub, Task 6 bản đầy đủ, cùng chữ ký.
- `openapi.Spec []byte` — Task 6 định nghĩa và dùng trong cùng task.
- Helper `firstN` (docs_test.go) và `keysOf`/`contains`/`indexOf` (openapi_contract_test.go)
  nằm ở hai package test khác nhau, không đụng tên nhau.
- `newTestServer` (package `httpserver_test`) và `newRESTServer` (package `test`) là hai
  package khác nhau — không xung đột.
