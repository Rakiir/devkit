// Package ipaddr lists the machine's IP addresses and asks a web service for
// its public address.
package ipaddr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"
)

// Scopes of an address.
const (
	ScopeLoopback  = "loopback"
	ScopeLinkLocal = "link-local"
	ScopePrivate   = "private"
	ScopeGlobal    = "global"
)

// Address is one IP address of a network interface.
type Address struct {
	Interface string `json:"interface"`
	Address   string `json:"address"`
	Prefix    int    `json:"prefix"`
	Family    string `json:"family"` // ipv4 or ipv6
	Scope     string `json:"scope"`
	Up        bool   `json:"up"`
	MAC       string `json:"mac,omitempty"`
	Primary   bool   `json:"primary"` // used for outgoing traffic by default
}

// Interface is what Local reads from one network interface. Tests build
// these by hand.
type Interface struct {
	Name     string
	Up       bool
	Loopback bool
	MAC      string
	Addrs    []net.Addr
}

// System returns the machine's interfaces.
func System() ([]Interface, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	out := make([]Interface, 0, len(ifaces))
	for _, ifc := range ifaces {
		addrs, err := ifc.Addrs()
		if err != nil {
			continue // an interface can vanish while it is read
		}
		out = append(out, Interface{
			Name:     ifc.Name,
			Up:       ifc.Flags&net.FlagUp != 0,
			Loopback: ifc.Flags&net.FlagLoopback != 0,
			MAC:      ifc.HardwareAddr.String(),
			Addrs:    addrs,
		})
	}
	return out, nil
}

// Addresses flattens interfaces into addresses. Without all, loopback and
// down interfaces are left out. primary is the address used for outgoing
// traffic, or invalid when unknown. The result is sorted by interface,
// then IPv4 before IPv6.
func Addresses(ifaces []Interface, all bool, primary netip.Addr) []Address {
	var out []Address
	for _, ifc := range ifaces {
		if !all && (!ifc.Up || ifc.Loopback) {
			continue
		}
		for _, a := range ifc.Addrs {
			pfx, ok := prefixOf(a)
			if !ok {
				continue
			}
			ip := pfx.Addr().Unmap()
			out = append(out, Address{
				Interface: ifc.Name,
				Address:   ip.String(),
				Prefix:    pfx.Bits(),
				Family:    family(ip),
				Scope:     Scope(ip),
				Up:        ifc.Up,
				MAC:       ifc.MAC,
				Primary:   primary.IsValid() && ip == primary.Unmap(),
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Interface != out[j].Interface {
			return out[i].Interface < out[j].Interface
		}
		return out[i].Family < out[j].Family
	})
	return out
}

func prefixOf(a net.Addr) (netip.Prefix, bool) {
	switch v := a.(type) {
	case *net.IPNet:
		ip, ok := netip.AddrFromSlice(v.IP)
		if !ok {
			return netip.Prefix{}, false
		}
		ones, _ := v.Mask.Size()
		if ip.Is4In6() {
			ip = ip.Unmap()
			if ones >= 96 {
				ones -= 96
			}
		}
		return netip.PrefixFrom(ip, ones), true
	case *net.IPAddr:
		ip, ok := netip.AddrFromSlice(v.IP)
		if !ok {
			return netip.Prefix{}, false
		}
		ip = ip.Unmap()
		return netip.PrefixFrom(ip, ip.BitLen()), true
	}
	return netip.Prefix{}, false
}

func family(ip netip.Addr) string {
	if ip.Is4() {
		return "ipv4"
	}
	return "ipv6"
}

// Scope classifies ip as loopback, link-local, private or global.
func Scope(ip netip.Addr) string {
	ip = ip.Unmap()
	switch {
	case ip.IsLoopback():
		return ScopeLoopback
	case ip.IsLinkLocalUnicast(), ip.IsLinkLocalMulticast():
		return ScopeLinkLocal
	case ip.IsPrivate(), isCGNAT(ip):
		return ScopePrivate
	}
	return ScopeGlobal
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func isCGNAT(ip netip.Addr) bool { return cgnat.Contains(ip) }

// PrimaryAddr returns the local address the system would use to reach the
// internet. It opens a UDP socket without sending anything, so it works
// offline as long as a default route exists.
func PrimaryAddr() (netip.Addr, bool) {
	for _, target := range []string{"192.0.2.1:9", "[2001:db8::1]:9"} { // documentation addresses
		conn, err := net.Dial("udp", target)
		if err != nil {
			continue
		}
		local, ok := conn.LocalAddr().(*net.UDPAddr)
		conn.Close()
		if ok {
			if ip, ok := netip.AddrFromSlice(local.IP); ok {
				return ip.Unmap(), true
			}
		}
	}
	return netip.Addr{}, false
}

// DefaultPublicServices answer a plain GET with the caller's address.
var DefaultPublicServices = []string{"https://checkip.amazonaws.com", "https://api.ipify.org"}

// maxReply is the most read from a public IP service.
const maxReply = 256

// Public asks each service in turn for the public address and returns the
// first valid answer with the service that gave it.
func Public(ctx context.Context, client *http.Client, services []string) (ip, service string, err error) {
	var errs []error
	for _, s := range services {
		ip, err := askService(ctx, client, s)
		if err == nil {
			return ip, s, nil
		}
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		errs = append(errs, fmt.Errorf("%s: %w", s, err))
	}
	return "", "", errors.Join(errs...)
}

func askService(ctx context.Context, client *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		var ue interface{ Unwrap() error }
		if errors.As(err, &ue) && ue.Unwrap() != nil {
			err = ue.Unwrap()
		}
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReply))
	if err != nil {
		return "", err
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(string(body)))
	if err != nil {
		return "", errors.New("reply is not an IP address")
	}
	return ip.Unmap().String(), nil
}
