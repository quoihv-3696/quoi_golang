package config

import (
	"fmt"
	"strings"

	"github.com/robfig/cron/v3"
)

const (
	// defaultDigestCron: mỗi 5 phút trong khung 07:00–09:55 giờ VN, để lượt lỗi tự chạy bù trong buổi sáng.
	defaultDigestCron      = "*/5 7-9 * * *"
	defaultDigestStaleDays = 3
	maxDigestStaleDays     = 60
)

// loadDigestCron đọc DIGEST_CRON (biểu thức 5 trường, giờ VN); sai cú pháp thì lỗi để app dừng lúc khởi động.
func loadDigestCron() (string, error) {
	spec := strings.TrimSpace(getenv("DIGEST_CRON", defaultDigestCron))
	if _, err := cron.ParseStandard(spec); err != nil {
		return "", fmt.Errorf("DIGEST_CRON=%q: %w", spec, err)
	}
	return spec, nil
}
