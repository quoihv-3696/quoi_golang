package ratelimit

import (
	"fmt"
	"time"

	"github.com/go-redis/redis_rate/v10"
)

// Profile chọn bộ giới hạn: standard cho môi trường thật, relaxed (×100) cho dev / e2e chạy lặp nhiều lần trên cùng
// Redis và mọi request đến từ một IP.
type Profile string

const (
	ProfileStandard Profile = "standard"
	ProfileRelaxed  Profile = "relaxed"

	relaxedFactor = 100
)

// ParseProfile đọc RATE_LIMIT_PROFILE; trống = standard.
func ParseProfile(s string) (Profile, error) {
	switch p := Profile(s); p {
	case "":
		return ProfileStandard, nil
	case ProfileStandard, ProfileRelaxed:
		return p, nil
	default:
		return "", fmt.Errorf("RATE_LIMIT_PROFILE=%q: cần %s hoặc %s", s, ProfileStandard, ProfileRelaxed)
	}
}

// AuthPolicies là các bucket của một loại tài khoản (công dân hoặc cán bộ).
type AuthPolicies struct {
	// LoginIP theo IP client, LoginID theo định danh đăng nhập đã băm (CCCD / email): chặn một IP thử nhiều tài khoản
	// và nhiều IP (botnet) dồn vào một tài khoản. Kho đếm lỗi → 503.
	LoginIP Policy
	LoginID Policy
	// RefreshFamily theo family của refresh token (một lần đăng nhập, gồm mọi token xoay từ đó): token đổi sau mỗi lần
	// refresh nên đếm theo token thì vòng lặp refresh thành công không bao giờ chạm giới hạn. RefreshIP theo IP làm trần
	// ngoài (kể cả token rác, không có family). Kho đếm lỗi → cho qua: refresh token tự nó là credential, còn chặn nhầm
	// là đăng xuất người dùng.
	RefreshFamily Policy
	RefreshIP     Policy
}

// PolicySet là mọi bucket rate limit của route xác thực.
type PolicySet struct {
	Citizen AuthPolicies
	Staff   AuthPolicies
	// Register theo IP (chỉ công dân tự đăng ký). Kho đếm lỗi → 503.
	Register Policy
	// ChatSend / ChatContacts theo id cán bộ (không phải IP): gửi tin (chống spam) và dò danh bạ. Kho đếm lỗi → 503.
	ChatSend     Policy
	ChatContacts Policy
}

// Policies dựng bộ bucket theo profile. Profile lạ được coi như standard (đã kiểm ở ParseProfile lúc đọc cấu hình).
func Policies(profile Profile) PolicySet {
	factor := 1
	if profile == ProfileRelaxed {
		factor = relaxedFactor
	}
	limit := func(rate, burst int, period time.Duration) redis_rate.Limit {
		return redis_rate.Limit{Rate: rate * factor, Burst: burst * factor, Period: period}
	}
	audience := func(aud string) AuthPolicies {
		return AuthPolicies{
			LoginIP:       Policy{Name: "login_ip_" + aud, Limit: limit(20, 10, time.Minute)},
			LoginID:       Policy{Name: "login_id_" + aud, Limit: limit(10, 5, time.Minute)},
			RefreshFamily: Policy{Name: "refresh_family_" + aud, Limit: limit(10, 5, time.Minute), FailOpen: true},
			RefreshIP:     Policy{Name: "refresh_ip_" + aud, Limit: limit(300, 100, time.Minute), FailOpen: true},
		}
	}
	return PolicySet{
		Citizen:  audience("citizen"),
		Staff:    audience("staff"),
		Register: Policy{Name: "register_ip", Limit: limit(10, 3, time.Hour)},
		// 30 tin / phút, 60 lần tìm danh bạ / phút mỗi cán bộ (burst = tối đa trong một phút).
		ChatSend:     Policy{Name: "chat_send", Limit: limit(30, 30, time.Minute)},
		ChatContacts: Policy{Name: "chat_contacts", Limit: limit(60, 60, time.Minute)},
	}
}
