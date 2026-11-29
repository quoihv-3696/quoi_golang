package ratelimit_test

import (
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/ratelimit"
)

func allPolicies(s ratelimit.PolicySet) []ratelimit.Policy {
	return []ratelimit.Policy{s.Register, s.ChatSend, s.ChatContacts,
		s.Citizen.LoginIP, s.Citizen.LoginID, s.Citizen.RefreshFamily, s.Citizen.RefreshIP,
		s.Staff.LoginIP, s.Staff.LoginID, s.Staff.RefreshFamily, s.Staff.RefreshIP}
}

// Bảng giới hạn của profile standard (đọc kèm docs/api.md); chỉ bucket refresh được fail-open.
func TestPolicies_Standard(t *testing.T) {
	s := ratelimit.Policies(ratelimit.ProfileStandard)
	want := map[string]struct {
		rate, burst int
		period      time.Duration
		failOpen    bool
	}{
		"register_ip":            {10, 3, time.Hour, false},
		"chat_send":              {30, 30, time.Minute, false},
		"chat_contacts":          {60, 60, time.Minute, false},
		"login_ip_citizen":       {20, 10, time.Minute, false},
		"login_id_citizen":       {10, 5, time.Minute, false},
		"refresh_family_citizen": {10, 5, time.Minute, true},
		"refresh_ip_citizen":     {300, 100, time.Minute, true},
		"login_ip_staff":         {20, 10, time.Minute, false},
		"login_id_staff":         {10, 5, time.Minute, false},
		"refresh_family_staff":   {10, 5, time.Minute, true},
		"refresh_ip_staff":       {300, 100, time.Minute, true},
	}
	seen := map[string]bool{}
	for _, p := range allPolicies(s) {
		w, ok := want[p.Name]
		if !ok || seen[p.Name] {
			t.Errorf("policy %q lạ hoặc trùng tên", p.Name)
			continue
		}
		seen[p.Name] = true
		if p.Limit.Rate != w.rate || p.Limit.Burst != w.burst || p.Limit.Period != w.period || p.FailOpen != w.failOpen {
			t.Errorf("%s = %+v fail-open %v; muốn %+v", p.Name, p.Limit, p.FailOpen, w)
		}
	}
	if len(seen) != len(want) {
		t.Errorf("có %d policy, muốn %d", len(seen), len(want))
	}
}

// relaxed nới mọi bucket ×100, giữ tên và chu kỳ (dev / e2e chạy lặp trên cùng Redis, mọi request chung một IP).
func TestPolicies_RelaxedMultipliesBy100(t *testing.T) {
	std, relaxed := allPolicies(ratelimit.Policies(ratelimit.ProfileStandard)), allPolicies(ratelimit.Policies(ratelimit.ProfileRelaxed))
	for i := range std {
		s, r := std[i], relaxed[i]
		if r.Name != s.Name || r.FailOpen != s.FailOpen || r.Limit.Period != s.Limit.Period ||
			r.Limit.Rate != 100*s.Limit.Rate || r.Limit.Burst != 100*s.Limit.Burst {
			t.Errorf("%s: relaxed %+v, standard %+v; muốn ×100", s.Name, r.Limit, s.Limit)
		}
	}
}

func TestParseProfile(t *testing.T) {
	for in, want := range map[string]ratelimit.Profile{"": ratelimit.ProfileStandard, "standard": ratelimit.ProfileStandard,
		"relaxed": ratelimit.ProfileRelaxed} {
		if got, err := ratelimit.ParseProfile(in); err != nil || got != want {
			t.Errorf("ParseProfile(%q) = %q, %v; muốn %q", in, got, err, want)
		}
	}
	if _, err := ratelimit.ParseProfile("off"); err == nil {
		t.Error(`ParseProfile("off") phải lỗi: không có profile tắt rate limit`)
	}
}

func TestTighter(t *testing.T) {
	allowed9 := ratelimit.Result{Allowed: true, Limit: 10, Remaining: 9, ResetAfter: 3 * time.Second}
	allowed4 := ratelimit.Result{Allowed: true, Limit: 5, Remaining: 4, ResetAfter: 6 * time.Second}
	blocked2s := ratelimit.Result{Limit: 5, RetryAfter: 2 * time.Second}
	blocked5s := ratelimit.Result{Limit: 10, RetryAfter: 5 * time.Second}
	cases := []struct {
		name       string
		a, b, want ratelimit.Result
	}{
		{"còn ít lượt hơn thắng", allowed9, allowed4, allowed4},
		{"thứ tự không quan trọng", allowed4, allowed9, allowed4},
		{"bị chặn thắng được qua", allowed4, blocked2s, blocked2s},
		{"cùng bị chặn: chờ lâu hơn thắng", blocked5s, blocked2s, blocked5s},
		{"cùng còn lượt: lâu đầy lại hơn thắng", allowed4, ratelimit.Result{Allowed: true, Limit: 10, Remaining: 4,
			ResetAfter: 30 * time.Second}, ratelimit.Result{Allowed: true, Limit: 10, Remaining: 4, ResetAfter: 30 * time.Second}},
	}
	for _, tc := range cases {
		if got := ratelimit.Tighter(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: %+v; muốn %+v", tc.name, got, tc.want)
		}
	}
}
