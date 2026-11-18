package cache

import "time"

// SetReadBudget đổi hạn mỗi lượt gọi Redis của c (mặc định ReadBudget) cho test.
func SetReadBudget(c *VersionedCache, d time.Duration) { c.readBudget = d }
