package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"inet.af/netaddr"
)

func TestIsIpExternal(t *testing.T) {
	for ip, external := range map[string]bool{
		"8.8.8.8":         true,
		"2001:4860::8888": true,
		"127.0.0.1":       false,
		"::1":             false,
		"10.1.2.3":        false,
		"172.16.0.1":      false,
		"192.168.1.1":     false,
		"fd00::1":         false,
		"100.64.0.1":      false, // RFC 6598 shared address space (CGNAT, Tailscale)
		"100.105.46.81":   false,
		"100.127.255.254": false,
		"100.63.255.255":  true,
		"100.128.0.1":     true,
	} {
		assert.Equal(t, external, IsIpExternal(netaddr.MustParseIP(ip)), ip)
		if external {
			assert.False(t, IsIpPrivate(netaddr.MustParseIP(ip)), ip)
		}
	}
}
