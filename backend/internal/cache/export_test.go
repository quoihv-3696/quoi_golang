package cache

import "time"

// SetReadBudget đổi hạn mỗi lượt gọi Redis của c (mặc định ReadBudget) cho test.
func SetReadBudget(c *VersionedCache, d time.Duration) { c.readBudget = d }

// WaitDrops chờ các lượt dọn key version cũ chạy nền của c xong (Invalidate không chờ).
func WaitDrops(c *VersionedCache) { c.drops.Wait() }
