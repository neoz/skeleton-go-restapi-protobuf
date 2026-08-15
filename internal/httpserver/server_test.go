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
