package discovery

import (
	"errors"
	"net"
	"strconv"
	"strings"

	"github.com/grandcat/zeroconf"
)

const Service = "_bitcoin-miner._tcp"

func Advertise(bind *net.TCPAddr, id, hostname, version string) (func(), error) {
	if bind == nil || bind.IP.IsLoopback() {
		return nil, errors.New("discovery requires a LAN API bind address")
	}
	all, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var interfaces []net.Interface
	var addresses []string
	for _, nic := range all {
		if nic.Flags&(net.FlagUp|net.FlagMulticast) != net.FlagUp|net.FlagMulticast || nic.Flags&net.FlagLoopback != 0 {
			continue
		}
		local, _ := nic.Addrs()
		before := len(addresses)
		for _, addr := range local {
			prefix, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := prefix.IP
			if !ip.IsGlobalUnicast() && !ip.IsLinkLocalUnicast() {
				continue
			}
			if bind.IP.IsUnspecified() {
				if (bind.IP.To4() != nil) != (ip.To4() != nil) {
					continue
				}
			} else if !ip.Equal(bind.IP) {
				continue
			}
			addresses = append(addresses, ip.String())
		}
		if len(addresses) > before {
			interfaces = append(interfaces, nic)
		}
	}
	if len(interfaces) == 0 {
		return nil, errors.New("no multicast interface with a reachable API address")
	}
	const label = "mining-agent-"
	name := label + id[:16]
	// TXT records can hold at most 255 bytes each.
	hostname = strings.TrimSpace(hostname)
	if len(hostname) > 240 {
		hostname = hostname[:240]
	}
	txt := []string{"deviceId=" + id, "hostname=" + hostname, "apiPort=" + strconv.Itoa(bind.Port), "version=" + version}
	for _, field := range txt {
		if len(field) > 255 {
			return nil, errors.New("discovery metadata exceeds the DNS TXT limit")
		}
	}
	server, err := zeroconf.RegisterProxy(name, Service, "local.", bind.Port, name+".local.", addresses, txt, interfaces)
	if err != nil {
		return nil, err
	}
	return server.Shutdown, nil
}
