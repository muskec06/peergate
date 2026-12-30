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
	"amd64": "c9a4aa27aaa67e0a01f0c2f09f9e6936256860a0c2d829c979424f5af7a36180",
	"arm64": "7715a3e396af81231412bfe63dbbd5ce6d1121532b8a56d0302f8a811da5b065",
	"armv6": "f348872aa0434ada8d3e20913fff897952531088967fde6c1851fffbdecd29d6",
	"386":   "7a6f032a9091900df1c3f42d9e6e745f856fb1101cf1705cf03f4f540f8b7d2a",
}

const releaseSumsVersion = "0.86.1"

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
