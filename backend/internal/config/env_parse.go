package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

// getIPNets đọc danh sách CIDR cách nhau bởi dấu phẩy ("10.0.0.0/8, 172.18.0.5"); IP đơn lẻ được hiểu là /32 (/128).
func getIPNets(key string) ([]*net.IPNet, error) {
	var nets []*net.IPNet
	for _, part := range strings.Split(os.Getenv(key), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if ip := net.ParseIP(part); ip != nil {
			bits := 8 * net.IPv6len
			if ip4 := ip.To4(); ip4 != nil {
				ip, bits = ip4, 8*net.IPv4len
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		_, ipNet, err := net.ParseCIDR(part)
		if err != nil {
			return nil, fmt.Errorf("%s: %q không phải IP hoặc CIDR", key, part)
		}
		nets = append(nets, ipNet)
	}
	return nets, nil
}

func getIntInRange(key string, fallback, minValue, maxValue int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minValue || n > maxValue {
		return 0, fmt.Errorf("%s=%q: cần số nguyên từ %d đến %d", key, v, minValue, maxValue)
	}
	return n, nil
}
