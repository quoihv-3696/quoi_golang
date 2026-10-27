// Package migrations chứa các file SQL thay đổi schema, đánh số tăng dần (NNNNNN_ten.up.sql / .down.sql),
// được nhúng vào binary và chạy bằng database.Migrate.
//
// File đã merge thì không sửa nữa: muốn đổi schema (thêm cột, đổi CHECK khi thêm giá trị enum...)
// thì tạo file mới bằng `make migrate-new NAME=ten_thay_doi`.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
