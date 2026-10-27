package docs

import _ "embed"

// SwaggerUIPage là trang Swagger UI (tải từ CDN), đọc spec ở /docs/swagger.json.
//
//go:embed swagger.html
var SwaggerUIPage []byte
