package enroll

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"text/template"

	"github.com/muskec06/peergate/internal/deploy"
	"github.com/muskec06/peergate/internal/plan"
	"github.com/muskec06/peergate/internal/version"
)

//go:embed gateway.sh.tmpl
var gatewayText string

var gatewayTemplate = template.Must(template.New("gateway").Option("missingkey=error").Parse(gatewayText))

// releaseSums are from netbird_<version>_checksums.txt of the official release,
// for the version in internal/deploy/versions.env.
var releaseSums = map[string]string{
	"amd64": "16cfa7c0c96c376abb4cc797ce9975ee0699320709b5e2244ab08203fcf93332",
	"arm64": "2b441827708e7714050695b5c1050a8e26eb15793933e9e9d9fc93335aba3a76",
	"armv6": "9e86a5a1c27576be8ed0d5aaf7bd993d2395eba23cc948352c65ff6024515c37",
	"386":   "d29e72521398bed8edd465ccf46920cec87d8d6f309a1f01ac9f86fd5de2d603",
}

const releaseSumsVersion = "0.86.0"

// What goes into the script stands between single quotes there.
var plainURL = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:[0-9]+)?$`)

type gatewayLAN struct{ CIDR, Virtual string }
type releaseSum struct{ Arch, SHA256 string }

// GatewayScript returns the shell script that makes a machine the gateway of a
// site. There is no secret in it.
func GatewayScript(p *plan.Plan, site, server string) ([]byte, error) {
	s, ok := p.Sites[site]
	if !ok {
		return nil, fmt.Errorf("the plan has no site %q", site)
	}
	u, err := url.Parse(server)
	if err != nil || !plainURL.MatchString(server) {
		return nil, fmt.Errorf("%q is not an address like https://netbird.example.com", server)
	}
	if u.Scheme != "https" && u.Hostname() != "netbird-server" { // the lab
		return nil, errors.New("the address of the server must begin with https://")
	}
	if v := deploy.NetBirdVersion(); v != releaseSumsVersion {
		return nil, fmt.Errorf("the checksums are for NetBird %s, but %s is deployed", releaseSumsVersion, v)
	}
	data := struct {
		Site, Version, URL, Overlay, NetBird string
		LANs                                 []gatewayLAN
		Sums                                 []releaseSum
	}{Site: site, Version: version.String(), URL: server, Overlay: p.Overlay.String(), NetBird: releaseSumsVersion}
	for _, name := range slices.Sorted(maps.Keys(s.LANs)) {
		lan := gatewayLAN{s.LANs[name].CIDR.String(), "-"}
		if v := s.LANs[name].Virtual; v.IsValid() {
			lan.Virtual = v.String()
		}
		data.LANs = append(data.LANs, lan)
	}
	for _, arch := range slices.Sorted(maps.Keys(releaseSums)) {
		data.Sums = append(data.Sums, releaseSum{arch, releaseSums[arch]})
	}
	var out bytes.Buffer
	err = gatewayTemplate.Execute(&out, data)
	return out.Bytes(), err
}
