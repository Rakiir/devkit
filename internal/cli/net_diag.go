package cli

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/Rakiir/devkit/internal/clierr"
	"github.com/Rakiir/devkit/internal/netutil/dnslookup"
	"github.com/Rakiir/devkit/internal/netutil/ipaddr"
	"github.com/Rakiir/devkit/internal/netutil/sslcheck"
	"github.com/Rakiir/devkit/internal/netutil/tcping"
	"github.com/Rakiir/devkit/internal/output"
)

// netHooks replace the machine and the network in tests.
type netHooks struct {
	interfaces     func() ([]ipaddr.Interface, error)
	primary        func() (netip.Addr, bool)
	publicServices []string
	resolver       dnslookup.Resolver
	lookupHost     func(ctx context.Context, host string) ([]string, error)
	sslRoots       *x509.CertPool
}

// --- net ip ---

type ipResult struct {
	Addresses []ipaddr.Address `json:"addresses"`
	Public    *string          `json:"public,omitempty"`
	Service   string           `json:"public_service,omitempty"`
}

func (a *app) netIPCommand() *cobra.Command {
	var all, public, v4, v6 bool
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "ip",
		Short: "Show the machine's IP addresses",
		Long: `Show the IP addresses of this machine's network interfaces, with their
prefix length and scope (private, global, link-local or loopback). The
address used for outgoing traffic by default is marked "primary".

Loopback and inactive interfaces are hidden unless --all is given. Nothing
is sent over the network unless --public is given: it asks
checkip.amazonaws.com (then api.ipify.org) for the address the internet
sees.

With --quiet only the addresses are printed, one per line (only the public
address with --public), which suits scripts.`,
		Example: a.examples(
			"net ip",
			"net ip --all",
			"net ip --public",
			"net ip -4 -q",
			"net ip --json",
		),
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if v4 && v6 {
				return clierr.Usage("-4 and -6 cannot be used together")
			}
			if timeout <= 0 {
				return clierr.Usage("--timeout must be positive")
			}
			list, primary := ipaddr.System, ipaddr.PrimaryAddr
			if a.netHooks.interfaces != nil {
				list, primary = a.netHooks.interfaces, a.netHooks.primary
			}
			ifaces, err := list()
			if err != nil {
				return clierr.Environment(err, "cannot list network interfaces")
			}
			p, _ := primary()
			res := ipResult{Addresses: []ipaddr.Address{}}
			for _, ad := range ipaddr.Addresses(ifaces, all, p) {
				if v4 && ad.Family != "ipv4" || v6 && ad.Family != "ipv6" {
					continue
				}
				res.Addresses = append(res.Addresses, ad)
			}
			if public {
				services := ipaddr.DefaultPublicServices
				if a.netHooks.publicServices != nil {
					services = a.netHooks.publicServices
				}
				ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
				defer cancel()
				ip, svc, err := ipaddr.Public(ctx, &http.Client{}, services)
				if err != nil {
					if cmd.Context().Err() != nil {
						return cmd.Context().Err()
					}
					return clierr.Environment(err, "cannot find the public address")
				}
				res.Public, res.Service = &ip, svc
			}
			return a.printer.Result(res, func(w io.Writer) error { return a.writeIP(w, res) })
		},
	}
	f := cmd.Flags()
	f.BoolVar(&all, "all", false, "include loopback and inactive interfaces")
	f.BoolVar(&public, "public", false, "also ask a web service for the public address")
	f.BoolVarP(&v4, "ipv4", "4", false, "only IPv4 addresses")
	f.BoolVarP(&v6, "ipv6", "6", false, "only IPv6 addresses")
	f.DurationVar(&timeout, "timeout", 5*time.Second, "time limit for --public")
	return cmd
}

func (a *app) writeIP(w io.Writer, res ipResult) error {
	if a.printer.Quiet() {
		if res.Public != nil {
			_, err := fmt.Fprintln(w, *res.Public)
			return err
		}
		for _, ad := range res.Addresses {
			if _, err := fmt.Fprintln(w, ad.Address); err != nil {
				return err
			}
		}
		return nil
	}
	if len(res.Addresses) > 0 {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "INTERFACE\tADDRESS\tSCOPE")
		for _, ad := range res.Addresses {
			note := ""
			if ad.Primary {
				note = "primary"
			}
			if !ad.Up {
				note = strings.TrimSpace(note + " down")
			}
			line := fmt.Sprintf("%s\t%s/%d\t%s", ad.Interface, ad.Address, ad.Prefix, ad.Scope)
			if note != "" {
				line += "\t" + note
			}
			fmt.Fprintln(tw, line)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	} else {
		a.printer.Infof("no addresses found (use --all to include loopback and inactive interfaces)")
	}
	if res.Public != nil {
		if _, err := fmt.Fprintf(w, "\npublic  %s\n", *res.Public); err != nil {
			return err
		}
	}
	return nil
}

// --- net dns ---

func (a *app) netDNSCommand() *cobra.Command {
	var (
		types   []string
		server  string
		timeout time.Duration
	)
	cmd := &cobra.Command{
		Use:   "dns <name | ip>",
		Short: "Look up DNS records",
		Long: fmt.Sprintf(`Look up the DNS records of a name: %s by default. Use
--type to choose others (%s, or "any" for all). An IP address is looked up
in reverse (PTR) instead. SRV names are given in full, such as
_sip._tcp.example.com.

Queries go to the system resolver, or to --server (an address, with port 53
unless another is given). The system resolver may answer from /etc/hosts or
a local cache. Record TTLs are not shown.

The command exits with code 1 when the name does not exist or has none of
the asked record types, and 3 when a query fails (timeout, unreachable or
failing server) and nothing was found.`, strings.Join(dnslookup.DefaultTypes, ", "), strings.Join(dnslookup.Types, ", ")),
		Example: a.examples(
			"net dns example.com",
			"net dns example.com --type mx,txt",
			"net dns example.com --server 1.1.1.1",
			"net dns 8.8.8.8",
			"net dns example.com -t a -q",
		),
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ts, err := dnslookup.ParseTypes(types)
			if err != nil {
				return clierr.Usage("--type: %s", err)
			}
			if timeout <= 0 {
				return clierr.Usage("--timeout must be positive")
			}
			name := strings.TrimSpace(args[0])
			if name == "" || strings.ContainsAny(name, " /") {
				return clierr.Usage("invalid name %q", args[0])
			}
			var r dnslookup.Resolver = a.netHooks.resolver
			if r == nil {
				nr, err := dnslookup.NewResolver(server)
				if err != nil {
					return clierr.Usage("--server: %s", err)
				}
				r = nr
			}
			res := dnslookup.Lookup(cmd.Context(), r, name, ts, timeout)
			if err := cmd.Context().Err(); err != nil {
				return err
			}
			for _, f := range res.Failures {
				a.printer.Warnf("%s lookup failed: %s", f.Type, f.Error)
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeDNS(w, res) }); err != nil {
				return err
			}
			switch {
			case len(res.Records) > 0:
				return nil
			case len(res.Failures) > 0:
				return clierr.Environment(nil, "DNS lookup of %s failed", res.Name)
			case res.NotFound:
				return fmt.Errorf("%s: no such name or no records of the asked types", res.Name)
			}
			return fmt.Errorf("%s: no records found", res.Name)
		},
	}
	f := cmd.Flags()
	f.StringSliceVarP(&types, "type", "t", nil, "record types to look up: "+strings.Join(dnslookup.Types, ", ")+" or any")
	f.StringVar(&server, "server", "", "DNS server to ask instead of the system resolver, such as 1.1.1.1")
	f.DurationVar(&timeout, "timeout", 5*time.Second, "time limit for each query")
	return cmd
}

func (a *app) writeDNS(w io.Writer, res dnslookup.Result) error {
	if a.printer.Quiet() {
		for _, r := range res.Records {
			if _, err := fmt.Fprintln(w, r.Value); err != nil {
				return err
			}
		}
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, r := range res.Records {
		value := r.Value
		switch {
		case r.Type == dnslookup.SRV:
			value = fmt.Sprintf("%d %d %d %s", *r.Priority, *r.Weight, *r.Port, r.Value)
		case r.Priority != nil:
			value = fmt.Sprintf("%d %s", *r.Priority, r.Value)
		case r.Type == dnslookup.TXT:
			value = strconv.Quote(r.Value)
		}
		fmt.Fprintf(tw, "%s\t%s\n", r.Type, value)
	}
	return tw.Flush()
}

// --- net ping ---

type pingResult struct {
	Host    string         `json:"host"`
	Address string         `json:"address"`
	Port    int            `json:"port"`
	Probes  []tcping.Probe `json:"probes"`
	tcping.Stats
}

func (a *app) netPingCommand() *cobra.Command {
	var (
		port              int
		count             int
		interval, timeout time.Duration
	)
	cmd := &cobra.Command{
		Use:   "ping <host[:port] | url>",
		Short: "Measure TCP connection time to a host",
		Long: `Measure how long it takes to open a TCP connection to a host, like ping
but over TCP: it needs no administrator rights, passes most firewalls that
block ICMP, and also tells you whether the port is open.

The port comes from the target ("db:5432"), from a URL's scheme
(https://example.com is 443), or from --port (default 443). The name is
resolved once, before the first probe. Each connection is closed as soon as
it opens; nothing is sent.

--count 0 probes until interrupted (Ctrl-C), then prints the statistics.
The command exits with code 1 when no probe connected, and 3 when the name
cannot be resolved.`,
		Example: a.examples(
			"net ping example.com",
			"net ping localhost:5432 -c 10",
			"net ping https://api.example.com --interval 200ms",
			"net ping example.com -c 0       # until Ctrl-C",
			"net ping example.com --json",
		),
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case count < 0:
				return clierr.Usage("--count must be 0 (until interrupted) or more")
			case interval < 0:
				return clierr.Usage("--interval cannot be negative")
			case timeout <= 0:
				return clierr.Usage("--timeout must be positive")
			case port < 1 || port > 65535:
				return clierr.Usage("--port must be between 1 and 65535")
			}
			host, p, err := tcping.SplitTarget(args[0], port)
			if err != nil {
				return clierr.Usage("%s", err)
			}
			if cmd.Flags().Changed("port") && p != port {
				return clierr.Usage("the target already names port %d; drop --port", p)
			}
			ip, err := a.resolveHost(cmd.Context(), host, timeout)
			if err != nil {
				return err
			}
			res := pingResult{Host: host, Address: ip, Port: p, Probes: []tcping.Probe{}}
			addr := net.JoinHostPort(ip, strconv.Itoa(p))
			if !a.printer.JSON() && !a.printer.Quiet() {
				label := host
				if host != ip {
					label += " (" + ip + ")"
				}
				fmt.Fprintf(a.printer.Stdout(), "TCP ping %s port %d\n", label, p)
			}
			res.Stats = tcping.Run(cmd.Context(), tcping.Options{Address: addr, Count: count, Interval: interval, Timeout: timeout},
				func(pr tcping.Probe) {
					res.Probes = append(res.Probes, pr)
					if a.printer.JSON() || a.printer.Quiet() {
						return
					}
					if pr.OK {
						fmt.Fprintf(a.printer.Stdout(), "connected to %s: seq=%d time=%.2f ms\n", addr, pr.Seq, *pr.RTTMS)
					} else {
						fmt.Fprintf(a.printer.Stdout(), "no connection to %s: seq=%d %s\n", addr, pr.Seq, pr.Error)
					}
				})
			if err := a.printer.Result(res, func(w io.Writer) error { return writePingStats(w, res) }); err != nil {
				return err
			}
			if res.Received == 0 {
				if res.Sent == 0 {
					return cmd.Context().Err()
				}
				return fmt.Errorf("no connection to %s port %d", host, p)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.IntVarP(&port, "port", "p", 443, "TCP port, when the target does not name one")
	f.IntVarP(&count, "count", "c", 4, "number of probes; 0 probes until interrupted")
	f.DurationVarP(&interval, "interval", "i", time.Second, "time between probes")
	f.DurationVar(&timeout, "timeout", 2*time.Second, "time limit for each connection (and for resolving the name)")
	return cmd
}

// resolveHost returns the first address of host (or host itself when it is
// an IP address), preferring IPv4.
func (a *app) resolveHost(ctx context.Context, host string, timeout time.Duration) (string, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.String(), nil
	}
	lookup := a.netHooks.lookupHost
	if lookup == nil {
		lookup = net.DefaultResolver.LookupHost
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	addrs, err := lookup(rctx, host)
	if err != nil || len(addrs) == 0 {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var de *net.DNSError
		if errors.As(err, &de) && de.IsNotFound {
			return "", clierr.Environment(nil, "cannot resolve %s: no such host", host)
		}
		return "", clierr.Environment(err, "cannot resolve %s", host)
	}
	for _, s := range addrs {
		if ip, err := netip.ParseAddr(s); err == nil && ip.Is4() {
			return s, nil
		}
	}
	return addrs[0], nil
}

func writePingStats(w io.Writer, res pingResult) error {
	line := fmt.Sprintf("%d sent, %d connected, %s%% loss", res.Sent, res.Received, strconv.FormatFloat(res.LossPct, 'f', -1, 64))
	if res.AvgMS != nil {
		line += fmt.Sprintf("; min/avg/max/stddev = %.2f/%.2f/%.2f/%.2f ms", *res.MinMS, *res.AvgMS, *res.MaxMS, *res.StdDevMS)
	}
	_, err := fmt.Fprintln(w, line)
	return err
}

// --- net ssl ---

type sslResult struct {
	sslcheck.Result
	OK      bool `json:"ok"`
	MinDays int  `json:"min_days"`
}

func (a *app) netSSLCommand() *cobra.Command {
	var (
		port       int
		serverName string
		minDays    int
		timeout    time.Duration
		chain      bool
	)
	cmd := &cobra.Command{
		Use:   "ssl <host[:port] | url>",
		Short: "Check a server's TLS certificate",
		Long: `Connect to a TLS server and check its certificate: who it was issued to
and by, the names it covers, when it expires, the protocol and cipher, and
whether the chain is trusted by this system for the host name.

The port comes from the target, a URL's scheme or --port (default 443).
--servername sets the name sent (SNI) and checked, for example when
connecting by IP address. --chain lists every certificate the server sent.
Only direct TLS is supported, not STARTTLS.

The command exits with code 1 when the certificate is not trusted (expired,
wrong name, unknown authority) or expires in fewer than --min-days days,
and 3 when no TLS connection could be made.`,
		Example: a.examples(
			"net ssl example.com",
			"net ssl https://api.example.com:8443",
			"net ssl 10.0.0.5 --servername internal.example.com",
			"net ssl example.com --min-days 30   # fail when expiring soon",
			"net ssl example.com --chain --json",
		),
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case timeout <= 0:
				return clierr.Usage("--timeout must be positive")
			case minDays < 0:
				return clierr.Usage("--min-days cannot be negative")
			case port < 1 || port > 65535:
				return clierr.Usage("--port must be between 1 and 65535")
			}
			host, p, err := tcping.SplitTarget(args[0], port)
			if err != nil {
				return clierr.Usage("%s", err)
			}
			if cmd.Flags().Changed("port") && p != port {
				return clierr.Usage("the target already names port %d; drop --port", p)
			}
			r, err := sslcheck.Check(cmd.Context(), sslcheck.Options{
				Address:    net.JoinHostPort(host, strconv.Itoa(p)),
				ServerName: serverName,
				Timeout:    timeout,
				Roots:      a.netHooks.sslRoots,
				Now:        a.env.Now(),
			})
			if err != nil {
				if cmd.Context().Err() != nil {
					return cmd.Context().Err()
				}
				return clierr.Environment(err, "no TLS connection to %s port %d", host, p)
			}
			res := sslResult{Result: r, MinDays: minDays}
			res.OK = r.Trusted && r.DaysLeft >= minDays
			if !chain && len(res.Chain) > 1 {
				res.Chain = res.Chain[:1]
			}
			if err := a.printer.Result(res, func(w io.Writer) error { return a.writeSSL(w, res, chain) }); err != nil {
				return err
			}
			switch {
			case !r.Trusted:
				return fmt.Errorf("%s: %s", r.ServerName, r.VerifyError)
			case !res.OK:
				return fmt.Errorf("%s: certificate expires in %d %s (minimum %d)", r.ServerName, r.DaysLeft, plural(r.DaysLeft, "day", "days"), minDays)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.IntVarP(&port, "port", "p", 443, "TCP port, when the target does not name one")
	f.StringVar(&serverName, "servername", "", "name to send (SNI) and verify; the target's host by default")
	f.IntVar(&minDays, "min-days", 0, "exit with code 1 when the certificate expires in fewer days")
	f.DurationVar(&timeout, "timeout", 10*time.Second, "time limit for connecting and the TLS handshake")
	f.BoolVar(&chain, "chain", false, "show every certificate the server sent, not only the server's own")
	return cmd
}

func (a *app) writeSSL(w io.Writer, res sslResult, chain bool) error {
	trust := "yes"
	if !res.Trusted {
		trust = "NO: " + res.VerifyError
	}
	rows := []output.KV{
		{Key: "server", Value: fmt.Sprintf("%s (%s)", res.Address, res.RemoteIP)},
		{Key: "trusted", Value: trust},
		{Key: "protocol", Value: "TLS " + res.Protocol + ", " + res.Cipher},
	}
	if res.ALPN != "" {
		rows = append(rows, output.KV{Key: "alpn", Value: res.ALPN})
	}
	for i, c := range res.Chain {
		if i > 0 && !chain {
			break
		}
		prefix := ""
		if chain {
			prefix = fmt.Sprintf("[%d] ", i)
			rows = append(rows, output.KV{Key: "", Value: ""})
		}
		names := strings.Join(append(append([]string{}, c.DNSNames...), c.IPAddresses...), ", ")
		rows = append(rows,
			output.KV{Key: prefix + "subject", Value: c.Subject},
			output.KV{Key: prefix + "issuer", Value: c.Issuer},
		)
		if names != "" {
			rows = append(rows, output.KV{Key: prefix + "names", Value: names})
		}
		rows = append(rows,
			output.KV{Key: prefix + "valid", Value: fmt.Sprintf("%s to %s (%s)", c.NotBefore.Format(time.DateOnly), c.NotAfter.Format(time.DateOnly), daysText(c.DaysLeft))},
			output.KV{Key: prefix + "key", Value: c.Key + ", " + c.SignatureAlg},
		)
		if a.printer.Verbose() || chain {
			rows = append(rows, output.KV{Key: prefix + "serial", Value: c.Serial}, output.KV{Key: prefix + "sha256", Value: c.SHA256})
		}
	}
	return a.printer.KeyValues(w, rows)
}

func daysText(n int) string {
	switch {
	case n < 0:
		return fmt.Sprintf("expired %d %s ago", -n, plural(-n, "day", "days"))
	case n == 0:
		return "expires today"
	}
	return fmt.Sprintf("%d %s left", n, plural(n, "day", "days"))
}
