package test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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

// doNoRedirect gui request va KHONG di theo redirect, de assert duoc status 3xx
// cung cac header Location/Set-Cookie.
func doNoRedirect(t *testing.T, method, url, body string) *http.Response {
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

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s loi: %v", method, url, err)
	}
	t.Cleanup(func() { resp.Body.Close() })

	return resp
}

// GET /v1/users:byEmail tra 301 kem Location — status 3xx den tu metadata x-http-code,
// khong phai tu gRPC code.
func TestGetUserByEmailReturns301(t *testing.T) {
	srv := newRESTServer(t)
	created := createUser(t, srv, "alice@example.com", "Alice")
	id, _ := created["id"].(string)

	resp := doNoRedirect(t, http.MethodGet,
		srv.URL+"/v1/users:byEmail?email="+url.QueryEscape("alice@example.com"), "")

	if resp.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("status = %d, mong doi 301", resp.StatusCode)
	}
	if got, want := resp.Header.Get("Location"), "/v1/users/"+id; got != want {
		t.Errorf("Location = %q, mong doi %q", got, want)
	}
	// Header phai di thang, khong bi boc prefix cua grpc-gateway.
	if got := resp.Header.Get("Grpc-Metadata-Location"); got != "" {
		t.Errorf("Location bi boc thanh Grpc-Metadata-Location = %q", got)
	}
	// Tin hieu noi bo khong duoc ro ri ra client.
	if got := resp.Header.Get("Grpc-Metadata-X-Http-Code"); got != "" {
		t.Errorf("x-http-code ro ri ra response: %q", got)
	}
}

// POST /v1/sessions tra 302 kem Set-Cookie.
func TestCreateSessionReturns302WithCookie(t *testing.T) {
	srv := newRESTServer(t)
	created := createUser(t, srv, "bob@example.com", "Bob")
	id, _ := created["id"].(string)

	resp := doNoRedirect(t, http.MethodPost, srv.URL+"/v1/sessions",
		`{"email":"bob@example.com"}`)

	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, mong doi 302", resp.StatusCode)
	}
	if got, want := resp.Header.Get("Location"), "/v1/users/"+id; got != want {
		t.Errorf("Location = %q, mong doi %q", got, want)
	}

	cookies := resp.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("nhan duoc %d cookie, mong doi 1: %v", len(cookies), resp.Header.Values("Set-Cookie"))
	}
	if cookies[0].Name != "sid" || cookies[0].Value == "" {
		t.Errorf("cookie = %+v, mong doi sid co gia tri", cookies[0])
	}
	if !cookies[0].HttpOnly {
		t.Error("cookie sid thieu HttpOnly")
	}
}

// Email khong ton tai van di duong loi thong thuong: gRPC code -> HTTP status.
func TestCreateSessionUnknownEmailReturns404(t *testing.T) {
	srv := newRESTServer(t)

	resp := doNoRedirect(t, http.MethodPost, srv.URL+"/v1/sessions",
		`{"email":"nobody@example.com"}`)

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, mong doi 404", resp.StatusCode)
	}
}

// Vong doi day du phia client: dang nhap lay cookie, roi dung cookie do doc /v1/users/me.
func TestSessionFlowEndToEnd(t *testing.T) {
	srv := newRESTServer(t)
	created := createUser(t, srv, "carol@example.com", "Carol")
	id, _ := created["id"].(string)

	login := doNoRedirect(t, http.MethodPost, srv.URL+"/v1/sessions",
		`{"email":"carol@example.com"}`)
	cookies := login.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("dang nhap khong tra cookie: %v", login.Header.Values("Set-Cookie"))
	}

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/v1/users/me", nil)
	if err != nil {
		t.Fatalf("tao request loi: %v", err)
	}
	req.AddCookie(cookies[0])

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /v1/users/me loi: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, body %s", resp.StatusCode, raw)
	}

	body := map[string]any{}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("giai ma body loi: %v", err)
	}
	if body["id"] != id {
		t.Errorf("id = %v, mong doi %v", body["id"], id)
	}
	if body["email"] != "carol@example.com" {
		t.Errorf("email = %v, mong doi carol@example.com", body["email"])
	}
}

// 401 chu khong phai 404: 404 co nghia la "/v1/users/me" da roi vao "/v1/users/{id}"
// voi id="me". Thu tu rpc trong proto quyet dinh dieu nay.
func TestGetCurrentUserWithoutCookieReturns401(t *testing.T) {
	srv := newRESTServer(t)

	status, _, raw := do(t, http.MethodGet, srv.URL+"/v1/users/me", "")

	if status != http.StatusUnauthorized {
		t.Errorf("status = %d, mong doi 401; body %s", status, raw)
	}
}

func TestGetCurrentUserWithBogusCookieReturns401(t *testing.T) {
	srv := newRESTServer(t)
	createUser(t, srv, "carol@example.com", "Carol")

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/v1/users/me", nil)
	if err != nil {
		t.Fatalf("tao request loi: %v", err)
	}
	req.AddCookie(&http.Cookie{Name: "sid", Value: "token-bia-dat"})

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /v1/users/me loi: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, mong doi 401", resp.StatusCode)
	}
}
