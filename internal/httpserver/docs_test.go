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

// Script CDN phai pin version va co Subresource Integrity, neu khong mot CDN bi chiem quyen
// se chay duoc script tuy y trong trang docs.
func TestDocsPageScriptIsPinnedAndIntegrityChecked(t *testing.T) {
	srv := newTestServer(t)

	resp, err := http.Get(srv.URL + "/docs")
	if err != nil {
		t.Fatalf("GET /docs loi: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("doc body loi: %v", err)
	}
	page := string(body)

	if !strings.Contains(page, `integrity="sha384-`) {
		t.Error("script CDN thieu thuoc tinh integrity")
	}
	if !strings.Contains(page, `crossorigin="anonymous"`) {
		t.Error("script CDN thieu crossorigin=anonymous, integrity se khong duoc kiem tra")
	}
	if !strings.Contains(page, "api-reference@") {
		t.Error("script CDN khong pin version")
	}
}

func firstN(s string, n int) string {
	if len(s) < n {
		return s
	}
	return s[:n]
}
