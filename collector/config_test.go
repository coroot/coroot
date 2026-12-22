package collector

import (
	"math/rand"
	"testing"

	"inet.af/netaddr"

	"github.com/coroot/coroot/model"
	"github.com/stretchr/testify/assert"
)

func TestSelectIP(t *testing.T) {
	check := func(expected string, from ...string) {
		var ips []netaddr.IP
		for _, s := range from {
			ips = append(ips, netaddr.MustParseIP(s))
		}
		for range 100 {
			rand.Shuffle(len(ips), func(i, j int) {
				ips[i], ips[j] = ips[j], ips[i]
			})
			assert.Equal(t, expected, SelectIP(ips).String())
		}
	}

	assert.Nil(t, SelectIP(nil))

	check("127.0.0.1", "127.0.0.1")
	check("192.168.0.1", "127.0.0.1", "192.168.0.1")
	check("192.168.0.1", "127.0.0.1", "192.168.0.2", "192.168.0.1")
	check("8.8.8.8", "127.0.0.1", "8.8.8.8")
	check("1.1.1.1", "127.0.0.1", "8.8.8.8", "1.1.1.1")
	check("192.168.0.1", "127.0.0.1", "8.8.8.8", "192.168.0.1")
	check("100.64.0.1", "127.0.0.1", "8.8.8.8", "192.168.0.1", "100.64.0.1")
	check("172.17.0.1", "127.0.0.1", "172.17.0.1", "172.17.0.3", "172.18.0.1")
}

func TestInstrumentationIP(t *testing.T) {
	const (
		oldIP = "10.0.1.11"
		newIP = "10.0.1.98"
	)

	check := func(expected string, listens map[model.Listen]bool) {
		t.Helper()
		ip := instrumentationIP(&model.Instance{TcpListens: listens}, "6379")
		if expected == "" {
			assert.Nil(t, ip)
			return
		}
		if assert.NotNil(t, ip) {
			assert.Equal(t, expected, ip.String())
		}
	}

	// the container got a new IP after a restart, the old listen is inactive
	check(newIP, map[model.Listen]bool{
		{IP: oldIP, Port: "6379"}: false,
		{IP: newIP, Port: "6379"}: true,
	})
	check(oldIP, map[model.Listen]bool{
		{IP: oldIP, Port: "6379"}: true,
		{IP: newIP, Port: "6379"}: false,
	})

	// an inactive private IP doesn't outrank an active public one
	check("8.8.8.8", map[model.Listen]bool{
		{IP: oldIP, Port: "6379"}:     false,
		{IP: "8.8.8.8", Port: "6379"}: true,
	})

	// no active listens on the port
	check("", nil)
	check("", map[model.Listen]bool{
		{IP: oldIP, Port: "6379"}: false,
		{IP: newIP, Port: "6379"}: false,
	})
	check("", map[model.Listen]bool{
		{IP: oldIP, Port: "6379"}: false,
		{IP: newIP, Port: "9121"}: true,
	})

	// several active listens are still ranked by SelectIP
	check("192.168.1.1", map[model.Listen]bool{
		{IP: "127.0.0.1", Port: "6379"}:   true,
		{IP: "172.17.0.1", Port: "6379"}:  true,
		{IP: "8.8.8.8", Port: "6379"}:     true,
		{IP: "192.168.1.1", Port: "6379"}: true,
	})
}
