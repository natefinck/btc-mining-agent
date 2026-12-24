package discovery

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/grandcat/zeroconf"
)

func Browse(ctx context.Context, ownID string) ([]string, error) {
	resolver, err := zeroconf.NewResolver()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	entries := make(chan *zeroconf.ServiceEntry)
	if err := resolver.Browse(ctx, Service, "local.", entries); err != nil {
		return nil, err
	}
	found := make(map[string]string)
	for entry := range entries {
		txt := map[string]string{}
		for _, item := range entry.Text {
			key, value, ok := strings.Cut(item, "=")
			if ok {
				txt[key] = strings.Map(func(r rune) rune {
					if unicode.IsControl(r) {
						return -1
					}
					return r
				}, value)
			}
		}
		id := txt["deviceId"]
		if id == "" || id == ownID || entry.Port < 1 || entry.Port > 65535 {
			continue
		}
		var addresses []string
		for _, ip := range append(entry.AddrIPv4, entry.AddrIPv6...) {
			if ip.IsGlobalUnicast() && !ip.IsLoopback() {
				addresses = append(addresses, "http://"+net.JoinHostPort(ip.String(), strconv.Itoa(entry.Port)))
			}
		}
		if len(addresses) == 0 {
			continue
		}
		sort.Strings(addresses)
		found[id] = fmt.Sprintf("%s  %s  %s  %s", txt["hostname"], strings.Join(addresses, ", "), txt["version"], id)
	}
	devices := make([]string, 0, len(found))
	for _, device := range found {
		devices = append(devices, device)
	}
	sort.Strings(devices)
	return devices, nil
}
