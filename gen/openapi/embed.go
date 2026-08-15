// Package openapi nhung OpenAPI spec sinh ra vao binary.
//
// Day la file viet tay duy nhat trong gen/. Vi vay buf.gen.yaml khong duoc bat `clean: true`.
package openapi

import _ "embed"

//go:embed openapi.yaml
var Spec []byte
