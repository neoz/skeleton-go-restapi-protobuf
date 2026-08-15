package test

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type openAPIDoc struct {
	OpenAPI string                                 `yaml:"openapi"`
	Paths   map[string]map[string]openAPIOperation `yaml:"paths"`
}

type openAPIOperation struct {
	OperationID string                     `yaml:"operationId"`
	Responses   map[string]openAPIResponse `yaml:"responses"`
}

type openAPIResponse struct {
	Description string         `yaml:"description"`
	Headers     map[string]any `yaml:"headers"`
}

const specPath = "../gen/openapi/openapi.yaml"

func readSpec(t *testing.T) string {
	t.Helper()

	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("khong doc duoc openapi.yaml, da chay `buf generate` chua? %v", err)
	}
	return string(raw)
}

func loadSpec(t *testing.T) openAPIDoc {
	t.Helper()

	var doc openAPIDoc
	if err := yaml.Unmarshal([]byte(readSpec(t)), &doc); err != nil {
		t.Fatalf("openapi.yaml khong parse duoc: %v", err)
	}
	return doc
}

func TestSpecIsOpenAPI3(t *testing.T) {
	doc := loadSpec(t)

	if !strings.HasPrefix(doc.OpenAPI, "3") {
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
		"UserService_GetUserByEmail",
		"UserService_CreateSession",
		"UserService_GetCurrentUser",
	}
	for _, want := range wantOperations {
		if !got[want] {
			t.Errorf("spec thieu operationId %q; spec dang co: %v", want, keysOf(got))
		}
	}
}

func TestSpecUsesProtoFieldNaming(t *testing.T) {
	raw := readSpec(t)

	// naming=proto phai giu snake_case; neu thay camelCase la cau hinh plugin sai.
	if !strings.Contains(raw, "display_name") {
		t.Error("spec khong chua field display_name, kiem tra opt naming=proto trong buf.gen.yaml")
	}
	if strings.Contains(raw, "displayName") {
		t.Error("spec chua displayName, opt naming=proto chua duoc ap dung")
	}
}

// findOperation tra ve operation co operationId tuong ung, o bat ky path/method nao.
func findOperation(t *testing.T, doc openAPIDoc, operationID string) openAPIOperation {
	t.Helper()

	for _, item := range doc.Paths {
		for _, op := range item {
			if op.OperationID == operationID {
				return op
			}
		}
	}
	t.Fatalf("spec khong co operationId %q", operationID)
	return openAPIOperation{}
}

// Status 3xx khong sinh tu google.api.http; no den tu annotation openapi.v3.operation
// trong proto. Test nay bat truong hop annotation bi xoa hoac gen bi cu.
func TestSpecKhaiBaoRedirect(t *testing.T) {
	doc := loadSpec(t)

	cases := []struct {
		operationID string
		status      string
	}{
		{"UserService_GetUserByEmail", "301"},
		{"UserService_CreateSession", "302"},
	}

	for _, tc := range cases {
		op := findOperation(t, doc, tc.operationID)

		resp, ok := op.Responses[tc.status]
		if !ok {
			t.Errorf("%s thieu response %q; dang co: %v", tc.operationID, tc.status, keysOfResponses(op.Responses))
			continue
		}
		if _, ok := resp.Headers["Location"]; !ok {
			t.Errorf("%s response %q thieu header Location", tc.operationID, tc.status)
		}
	}
}

func TestSpecKhaiBaoSetCookie(t *testing.T) {
	doc := loadSpec(t)

	op := findOperation(t, doc, "UserService_CreateSession")

	resp, ok := op.Responses["302"]
	if !ok {
		t.Fatalf("UserService_CreateSession thieu response 302")
	}
	if _, ok := resp.Headers["Set-Cookie"]; !ok {
		t.Errorf("response 302 thieu header Set-Cookie; dang co: %v", resp.Headers)
	}
}

func keysOfResponses(m map[string]openAPIResponse) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func keysOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
