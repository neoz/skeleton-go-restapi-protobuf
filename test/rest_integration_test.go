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
