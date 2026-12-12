package network

import (
	"net"
	"sort"
	"strconv"
)

// InterfaceInfo is a dashboard-friendly view of host interfaces.
type InterfaceInfo struct {
	Name        string   `json:"name"`
	Up          bool     `json:"up"`
	Loopback    bool     `json:"loopback"`
	Multicast   bool     `json:"multicast"`
	MTU         int      `json:"mtu"`
	HardwareAddr string  `json:"hardware_addr"`
	IPv4        []string `json:"ipv4"`
	IPv6        []string `json:"ipv6"`
	PrimaryIPv4 string   `json:"primary_ipv4"`
}

// HostNetwork returns local interface/IP details without any external calls.
func HostNetwork() ([]InterfaceInfo, *InterfaceInfo, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, nil, err
	}

	out := make([]InterfaceInfo, 0, len(ifaces))
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		info := InterfaceInfo{
			Name:         iface.Name,
			Up:           iface.Flags&net.FlagUp != 0,
			Loopback:     iface.Flags&net.FlagLoopback != 0,
			Multicast:    iface.Flags&net.FlagMulticast != 0,
			MTU:          iface.MTU,
			HardwareAddr: iface.HardwareAddr.String(),
		}

		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP
			if ip == nil {
				continue
			}
			if v4 := ip.To4(); v4 != nil {
				cidr := v4.String() + "/" + maskBits(ipnet.Mask)
				info.IPv4 = append(info.IPv4, cidr)
				if info.PrimaryIPv4 == "" && isLikelyLANIPv4(v4) {
					info.PrimaryIPv4 = cidr
				}
			} else {
				cidr := ip.String() + "/" + maskBits(ipnet.Mask)
				info.IPv6 = append(info.IPv6, cidr)
			}
		}

		if len(info.IPv4) > 0 || len(info.IPv6) > 0 || info.Up {
			out = append(out, info)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})

	var primary *InterfaceInfo
	for i := range out {
		if out[i].PrimaryIPv4 != "" && out[i].Up && !out[i].Loopback {
			primary = &out[i]
			break
		}
	}
	if primary == nil {
		for i := range out {
			if out[i].Up && !out[i].Loopback && len(out[i].IPv4) > 0 {
				copy := out[i]
				copy.PrimaryIPv4 = out[i].IPv4[0]
				primary = &copy
				break
			}
		}
	}

	return out, primary, nil
}

func maskBits(m net.IPMask) string {
	ones, _ := m.Size()
	return strconv.Itoa(ones)
}

func isLikelyLANIPv4(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if ip[0] == 10 {
		return true
	}
	if ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31 {
		return true
	}
	if ip[0] == 192 && ip[1] == 168 {
		return true
	}
	if ip[0] == 169 && ip[1] == 254 {
		return false
	}
	return true
}
