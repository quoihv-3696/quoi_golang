package database

import (
	"log"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open kết nối Postgres. Schema do Migrate (file SQL trong backend/migrations) quản lý, GORM chỉ đọc / ghi dữ liệu.
func Open(dsn string, logLevel logger.LogLevel) (*gorm.DB, error) {
	return gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger:         NewLogger(log.New(os.Stdout, "\r\n", log.LstdFlags), logLevel),
		TranslateError: true,
	})
}

// NewLogger là logger SQL của GORM, chỉ ghi câu lệnh với placeholder ($1, $2...) chứ không ghi giá trị:
// logger mặc định in cả tham số khi query lỗi, làm lộ CCCD, họ tên, hash mật khẩu vào log.
// "record not found" là kết quả bình thường (vd. đăng nhập sai CCCD) nên không ghi.
func NewLogger(w logger.Writer, logLevel logger.LogLevel) logger.Interface {
	return logger.New(w, logger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  logLevel,
		IgnoreRecordNotFoundError: true,
		ParameterizedQueries:      true,
	})
}
