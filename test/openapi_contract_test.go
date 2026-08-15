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
	OperationID string `yaml:"operationId"`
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

func keysOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
