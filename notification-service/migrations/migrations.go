// Package migrations chứa file SQL của DB notification_service (NNNNNN_ten.up.sql / .down.sql, đánh số riêng với
// backend/migrations), nhúng vào binary và chạy bằng database.Migrate. File đã merge thì không sửa: tạo file mới bằng
// `make migrate-new SERVICE=notification NAME=ten_thay_doi`.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
