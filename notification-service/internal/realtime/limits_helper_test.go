package realtime_test

import (
	"time"

	"github.com/go-redis/redis_rate/v10"
)

func redisLimit(perMinute int) redis_rate.Limit {
	return redis_rate.Limit{Rate: perMinute, Burst: perMinute, Period: time.Minute}
}
