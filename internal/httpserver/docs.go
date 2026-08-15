package httpserver

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"go-restapi-protobuf/gen/openapi"
)

// docsPage tai Scalar tu CDN, pin version va kiem tra bang Subresource Integrity.
// Hash duoi la SHA-384 cua chinh bundle version 1.25.0; doi version thi phai tinh lai hash.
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
      integrity="sha384-VPR3QD7bdyIR9EHf6dRrFXz7NO0yJV7/UCVTLQ6e7a0wgzot5WaxvciVrrYOKEpU"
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
