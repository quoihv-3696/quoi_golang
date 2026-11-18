package ratelimit

import "net/netip"

// ipv6PrefixBits: một thuê bao / máy thường được cấp cả dải /64 và tự đổi địa chỉ trong dải đó (privacy extensions),
// nên đếm theo từng địa chỉ IPv6 thì đổi địa chỉ là né được giới hạn.
const ipv6PrefixBits = 64

// IPKey chuẩn hóa IP client làm subject của bucket theo IP: IPv4 (kể cả dạng IPv4-mapped "::ffff:a.b.c.d") giữ nguyên,
// IPv6 lấy prefix /64 ("2001:db8:1:2::/64"). Chuỗi không phải IP được trả nguyên (không xảy ra với c.RealIP()).
func IPKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}
	return netip.PrefixFrom(addr, ipv6PrefixBits).Masked().String()
}
