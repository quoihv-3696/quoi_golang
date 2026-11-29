package ids_test

import (
	"regexp"
	"testing"

	"github.com/awesome-academy/quoi_golang/notification-service/internal/ids"
)

func TestNewUUID_FormatAndUniqueness(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	seen := map[string]bool{}
	for range 100 {
		id := ids.NewUUID()
		if !re.MatchString(id) || seen[id] {
			t.Fatalf("uuid %q sai định dạng hoặc trùng", id)
		}
		seen[id] = true
	}
}
