package hostcheck

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Host returns the System of the machine this runs on.
func Host() System {
	return System{
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		CPUs:        runtime.NumCPU(),
		Now:         time.Now,
		Memory:      memory,
		FreeDisk:    freeDisk,
		ClockSynced: clockSynced,
		HasIPv6: func() bool {
			_, err := os.Stat("/proc/net/if_inet6")
			return err == nil
		},
		Listening:  listening,
		Docker:     docker,
		Lookup:     lookup,
		Addresses:  addresses,
		ServedCert: servedCert,
	}
}

func memory() (uint64, error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return parseMeminfo(f)
}

func parseMeminfo(r io.Reader) (uint64, error) {
	for sc := bufio.NewScanner(r); sc.Scan(); {
		if fields := strings.Fields(sc.Text()); len(fields) == 3 && fields[0] == "MemTotal:" {
			kib, err := strconv.ParseUint(fields[1], 10, 64)
			return kib << 10, err
		}
	}
	return 0, errors.New("no MemTotal in /proc/meminfo")
}

// listening reads the kernel's socket tables, so it neither opens a port nor
// needs root.
func listening(network string) (map[int]bool, error) {
	ports := map[int]bool{}
	for _, name := range []string{network, network + "6"} {
		f, err := os.Open("/proc/net/" + name)
		if errors.Is(err, fs.ErrNotExist) && name != network {
			continue // no IPv6
		}
		if err != nil {
			return nil, err
		}
		err = parseSockets(f, network == "tcp", ports)
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	return ports, nil
}

// parseSockets adds the local ports of a /proc/net socket table to ports, for
// TCP only those in state LISTEN.
func parseSockets(r io.Reader, tcp bool, ports map[int]bool) error {
	sc := bufio.NewScanner(r)
	sc.Scan() // header
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 {
			continue
		}
		if tcp && fields[3] != "0A" {
			continue
		}
		_, hex, _ := strings.Cut(fields[1], ":")
		n, err := strconv.ParseUint(hex, 16, 16)
		if err != nil {
			return fmt.Errorf("unexpected socket table line %q", sc.Text())
		}
		ports[int(n)] = true
	}
	return sc.Err()
}

func docker(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		first, _, _ := strings.Cut(strings.TrimSpace(string(exit.Stderr)), "\n")
		return "", fmt.Errorf("%w: %s", err, first)
	}
	return strings.TrimSpace(string(out)), err
}

func lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	found, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	for i := range found {
		found[i] = found[i].Unmap()
	}
	return found, err
}

func addresses() ([]netip.Addr, error) {
	list, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, a := range list {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			out = append(out, p.Addr().Unmap())
		}
	}
	return out, nil
}

// servedCert returns the certificates this host presents for domain.
func servedCert(ctx context.Context, domain string) ([]*x509.Certificate, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// The certificate is judged by the caller and no data is sent.
	d := tls.Dialer{Config: &tls.Config{ServerName: domain, InsecureSkipVerify: true}}
	conn, err := d.DialContext(ctx, "tcp", "127.0.0.1:443")
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return conn.(*tls.Conn).ConnectionState().PeerCertificates, nil
}
