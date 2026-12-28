// Package plan reads the network plan: the declarative files that describe
// sites, their networks, roles and who may reach what.
package plan

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Files of a plan directory. The name of a site file is the ID of the site.
const (
	orgFile  = "organization.yaml"
	sitesDir = "sites"
	siteExt  = ".yaml"
)

const formatVersion = 1

// Plan is the wanted network.
type Plan struct {
	Name        string
	Overlay     netip.Prefix // addresses NetBird gives to devices
	VirtualPool netip.Prefix // where virtual LANs may be; may be unset
	Roles       map[string]Role
	Sites       map[string]*Site
	Access      map[string]Rule

	overlayPos, poolPos Pos
}

// Role is a group of users or devices with the same rights.
type Role struct {
	Description string
}

// Site is a place with one or more gateways and the networks behind them.
type Site struct {
	Name string
	Tags []string
	LANs map[string]*LAN
}

// LAN is a network behind the gateways of a site.
type LAN struct {
	CIDR netip.Prefix
	// Virtual is the range under which the others see the LAN, if its own is
	// used at more than one site. The gateway translates one to one.
	Virtual netip.Prefix
	Devices map[string]Device

	pos, virtualPos Pos
}

// Device is something in a LAN that cannot run a client.
type Device struct {
	Address netip.Addr
	pos     Pos
}

// Rule lets roles reach targets.
type Rule struct {
	Description string
	From        []string // roles
	To          []Target
	Protocol    string // tcp, udp, icmp or all
	Ports       []PortRange
}

// Target is one destination of a rule. Exactly one of Role, Site, Tag and
// Gateway is set; "*" as Site or Gateway means every site. LAN and Device narrow
// a site down.
type Target struct {
	Role, Site, Tag, LAN, Device string
	Gateway                      string // the gateways of this site themselves
}

// PortRange is First to Last, both included.
type PortRange struct{ First, Last uint16 }

// Pos is a place in the plan files.
type Pos struct {
	File string
	Line int
}

// Problem is something wrong in the plan.
type Problem struct {
	Pos
	Warning bool
	Text    string
}

func (p Problem) String() string {
	level := "error"
	if p.Warning {
		level = "warning"
	}
	if p.Line == 0 {
		return fmt.Sprintf("%s: %s: %s", p.File, level, p.Text)
	}
	return fmt.Sprintf("%s:%d: %s: %s", p.File, p.Line, level, p.Text)
}

// HasErrors tells whether the plan cannot be used.
func HasErrors(list []Problem) bool {
	return slices.ContainsFunc(list, func(p Problem) bool { return !p.Warning })
}

// The files as they are written. Values that need more than a type check are
// strings here, so that every message can name the line.
type (
	orgYAML struct {
		Version     int                 `yaml:"version"`
		Name        string              `yaml:"name"`
		Overlay     string              `yaml:"overlay"`
		VirtualPool string              `yaml:"virtual_pool"`
		Roles       map[string]roleYAML `yaml:"roles"`
		Access      map[string]ruleYAML `yaml:"access"`
	}
	roleYAML struct {
		Description string `yaml:"description"`
	}
	ruleYAML struct {
		Description string   `yaml:"description"`
		From        []string `yaml:"from"`
		To          []string `yaml:"to"`
		Protocol    string   `yaml:"protocol"`
		Ports       []string `yaml:"ports"`
	}
	siteYAML struct {
		Name string             `yaml:"name"`
		Tags []string           `yaml:"tags"`
		LANs map[string]lanYAML `yaml:"lans"`
	}
	lanYAML struct {
		CIDR    string            `yaml:"cidr"`
		Virtual string            `yaml:"virtual"`
		Devices map[string]string `yaml:"devices"`
	}
)

// file is a parsed file that knows its lines.
type file struct {
	name string
	root *yaml.Node
}

// at finds the line of a value by its keys and list indexes; the nearest parent
// if it is not there.
func (f file) at(path ...any) Pos {
	pos := Pos{File: f.name}
	n := f.root
	if n != nil && n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		n = n.Content[0]
	}
	for _, step := range path {
		if n == nil {
			break
		}
		var next *yaml.Node
		switch key := step.(type) {
		case string:
			for i := 0; n.Kind == yaml.MappingNode && i+1 < len(n.Content); i += 2 {
				if n.Content[i].Value == key {
					next = n.Content[i+1]
					pos.Line = n.Content[i].Line
				}
			}
		case int:
			if n.Kind == yaml.SequenceNode && key < len(n.Content) {
				next = n.Content[key]
				pos.Line = next.Line
			}
		}
		n = next
	}
	return pos
}

type loader struct {
	dir      string
	problems []Problem
}

func (l *loader) add(pos Pos, format string, args ...any) {
	l.problems = append(l.problems, Problem{Pos: pos, Text: fmt.Sprintf(format, args...)})
}

// Load reads the plan in dir and returns everything that is wrong with it. The
// error is for a directory that cannot be read.
func Load(dir string) (*Plan, []Problem, error) {
	l := &loader{dir: dir}
	p := &Plan{Roles: map[string]Role{}, Sites: map[string]*Site{}, Access: map[string]Rule{}}

	var org orgYAML
	f, ok, err := l.read(orgFile, &org)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		// The rest would only repeat that the first file is broken.
		return p, l.problems, nil
	}
	entries, err := os.ReadDir(filepath.Join(dir, sitesDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	if org.Version != formatVersion {
		l.add(f.at("version"), "version must be %d", formatVersion)
	}
	if org.Name == "" {
		l.add(f.at("name"), "name is missing")
	}
	p.Name = org.Name
	p.overlayPos, p.poolPos = f.at("overlay"), f.at("virtual_pool")
	p.Overlay = l.prefix(p.overlayPos, "overlay", org.Overlay)
	if org.VirtualPool != "" {
		p.VirtualPool = l.prefix(p.poolPos, "virtual_pool", org.VirtualPool)
	}
	for _, id := range sorted(org.Roles) {
		l.id(f.at("roles", id), "role", id)
		p.Roles[id] = Role(org.Roles[id])
	}
	broken := false
	for _, e := range entries {
		id, isYAML := strings.CutSuffix(e.Name(), siteExt)
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if !isYAML || !e.Type().IsRegular() {
			l.add(Pos{File: sitesDir + "/" + e.Name()}, "only files named <site>%s belong here", siteExt)
			continue
		}
		site, ok, err := l.site(id)
		if err != nil {
			return nil, nil, err
		}
		p.Sites[id] = site
		broken = broken || !ok
	}
	for _, id := range sorted(org.Access) {
		l.id(f.at("access", id), "access rule", id)
		// Rules may name what is in a file that could not be read.
		p.Access[id] = l.rule(f, id, org.Access[id], p, broken)
	}
	return p, l.problems, nil
}

// read parses one file. ok is false if its content cannot be used.
func (l *loader) read(name string, out any) (f file, ok bool, err error) {
	f.name = name
	data, err := os.ReadFile(filepath.Join(l.dir, filepath.FromSlash(name)))
	if err != nil {
		return f, false, err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		l.syntax(name, err)
		return f, false, nil
	}
	f.root = &root
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(out); errors.Is(err, io.EOF) {
		l.add(Pos{File: name}, "the file is empty")
		return f, false, nil
	} else if err != nil {
		l.syntax(name, err)
		return f, false, nil
	}
	if err := dec.Decode(new(yaml.Node)); !errors.Is(err, io.EOF) {
		l.add(Pos{File: name}, "only one YAML document per file")
		return f, false, nil
	}
	return f, true, nil
}

var (
	lineError    = regexp.MustCompile(`^(?:yaml: )?line (\d+): (.*)$`)
	unknownField = regexp.MustCompile(`^field (\S+) not found in type .*$`)
	wrongType    = regexp.MustCompile("^cannot unmarshal \\S+ (`.*` )?into .*$")
)

// syntax turns the messages of the YAML package into ours.
func (l *loader) syntax(name string, err error) {
	messages := []string{err.Error()}
	var typeErr *yaml.TypeError
	if errors.As(err, &typeErr) {
		messages = typeErr.Errors
	}
	for _, text := range messages {
		pos := Pos{File: name}
		if m := lineError.FindStringSubmatch(text); m != nil {
			pos.Line, _ = strconv.Atoi(m[1])
			text = m[2]
		}
		if m := unknownField.FindStringSubmatch(text); m != nil {
			text = fmt.Sprintf("unknown key %q", m[1])
		} else if m := wrongType.FindStringSubmatch(text); m != nil {
			text = strings.TrimSpace("wrong kind of value " + strings.TrimSpace(m[1]))
		}
		l.add(pos, "%s", strings.TrimPrefix(text, "yaml: "))
	}
}

// IDs become parts of names in NetBird and Terraform.
var idPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

func (l *loader) id(pos Pos, what, id string) {
	if len(id) > 40 || !idPattern.MatchString(id) {
		l.add(pos, "%s %q: use at most 40 lower-case letters, digits and single dashes, beginning with a letter", what, id)
	}
}

func (l *loader) prefix(pos Pos, what, text string) netip.Prefix {
	if text == "" {
		l.add(pos, "%s is missing", what)
		return netip.Prefix{}
	}
	p, err := netip.ParsePrefix(text)
	if err != nil || !p.Addr().Is4() {
		l.add(pos, "%s: %q is not an IPv4 range such as 192.168.10.0/24", what, text)
		return netip.Prefix{}
	}
	if p != p.Masked() {
		l.add(pos, "%s: %s has host bits set; the range is %s", what, p, p.Masked())
		return netip.Prefix{}
	}
	return p
}

func (l *loader) site(id string) (*Site, bool, error) {
	var y siteYAML
	f, ok, err := l.read(sitesDir+"/"+id+siteExt, &y)
	s := &Site{Name: y.Name, Tags: y.Tags, LANs: map[string]*LAN{}}
	if err != nil || !ok {
		return s, false, err
	}
	l.id(Pos{File: f.name}, "site", id)
	if y.Name == "" {
		l.add(f.at("name"), "name is missing")
	}
	for i, tag := range y.Tags {
		l.id(f.at("tags", i), "tag", tag)
	}
	if len(y.LANs) == 0 {
		l.add(f.at("lans"), "a site needs at least one LAN")
	}
	for _, name := range sorted(y.LANs) {
		in := y.LANs[name]
		l.id(f.at("lans", name), "LAN", name)
		lan := &LAN{
			Devices: map[string]Device{},
			pos:     f.at("lans", name, "cidr"), virtualPos: f.at("lans", name, "virtual"),
		}
		lan.CIDR = l.prefix(lan.pos, "cidr", in.CIDR)
		if in.Virtual != "" {
			lan.Virtual = l.prefix(lan.virtualPos, "virtual", in.Virtual)
		}
		for _, device := range sorted(in.Devices) {
			pos := f.at("lans", name, "devices", device)
			l.id(pos, "device", device)
			addr, err := netip.ParseAddr(in.Devices[device])
			if err != nil || !addr.Is4() {
				l.add(pos, "device %s: %q is not an IPv4 address", device, in.Devices[device])
				continue
			}
			lan.Devices[device] = Device{addr, pos}
		}
		s.LANs[name] = lan
	}
	return s, true, nil
}

func (l *loader) rule(f file, id string, in ruleYAML, p *Plan, incomplete bool) Rule {
	r := Rule{Description: in.Description, From: in.From, Protocol: in.Protocol}
	at := func(path ...any) Pos { return f.at(append([]any{"access", id}, path...)...) }
	if len(in.From) == 0 {
		l.add(at("from"), "access rule %s: from is missing", id)
	}
	for i, role := range in.From {
		if _, ok := p.Roles[role]; !ok {
			l.add(at("from", i), "access rule %s: there is no role %q", id, role)
		}
	}
	if len(in.To) == 0 {
		l.add(at("to"), "access rule %s: to is missing", id)
	}
	for i, text := range in.To {
		t, err := parseTarget(text)
		if err == nil && !(incomplete && t.Role == "") {
			err = p.checkTarget(t)
		}
		if err != nil {
			l.add(at("to", i), "access rule %s: %v", id, err)
			continue
		}
		r.To = append(r.To, t)
	}
	switch in.Protocol {
	case "tcp", "udp":
	case "icmp", "all":
		if len(in.Ports) > 0 {
			l.add(at("ports"), "access rule %s: protocol %s has no ports", id, in.Protocol)
		}
	default:
		l.add(at("protocol"), "access rule %s: protocol must be tcp, udp, icmp or all", id)
	}
	for i, text := range in.Ports {
		ports, err := parsePorts(text)
		if err != nil {
			l.add(at("ports", i), "access rule %s: %v", id, err)
			continue
		}
		r.Ports = append(r.Ports, ports)
	}
	return r
}

func parseTarget(text string) (Target, error) {
	bad := fmt.Errorf("%q is not a target; use role:<role>, tag:<tag>, gateway:<site>, gateway:*, site:<site>[/<lan>[/<device>]] or site:*", text)
	kind, name, ok := strings.Cut(text, ":")
	if !ok || name == "" {
		return Target{}, bad
	}
	switch kind {
	case "role":
		return Target{Role: name}, nil
	case "tag":
		return Target{Tag: name}, nil
	case "gateway":
		return Target{Gateway: name}, nil
	case "site":
		parts := strings.Split(name, "/")
		if len(parts) > 3 || slices.Contains(parts, "") || (parts[0] == "*" && len(parts) > 1) {
			return Target{}, bad
		}
		parts = append(parts, "", "")
		return Target{Site: parts[0], LAN: parts[1], Device: parts[2]}, nil
	}
	return Target{}, bad
}

func (p *Plan) checkTarget(t Target) error {
	switch {
	case t.Role != "":
		if _, ok := p.Roles[t.Role]; !ok {
			return fmt.Errorf("there is no role %q", t.Role)
		}
	case t.Tag != "":
		for _, s := range p.Sites {
			if slices.Contains(s.Tags, t.Tag) {
				return nil
			}
		}
		return fmt.Errorf("no site has the tag %q", t.Tag)
	case t.Gateway != "":
		if _, ok := p.Sites[t.Gateway]; !ok && t.Gateway != "*" {
			return fmt.Errorf("there is no site %q", t.Gateway)
		}
	case t.Site != "*":
		site, ok := p.Sites[t.Site]
		if !ok {
			return fmt.Errorf("there is no site %q", t.Site)
		}
		if t.LAN == "" {
			return nil
		}
		lan, ok := site.LANs[t.LAN]
		if !ok {
			return fmt.Errorf("site %s has no LAN %q", t.Site, t.LAN)
		}
		if _, ok := lan.Devices[t.Device]; !ok && t.Device != "" {
			return fmt.Errorf("LAN %s of site %s has no device %q", t.LAN, t.Site, t.Device)
		}
	}
	return nil
}

func parsePorts(text string) (PortRange, error) {
	first, last, isRange := strings.Cut(text, "-")
	if !isRange {
		last = first
	}
	a, errA := strconv.ParseUint(first, 10, 16)
	b, errB := strconv.ParseUint(last, 10, 16)
	if errA != nil || errB != nil || a == 0 || b < a {
		return PortRange{}, fmt.Errorf("%q is not a port or a range such as 8000-8010", text)
	}
	return PortRange{uint16(a), uint16(b)}, nil
}

func sorted[K cmp.Ordered, V any](m map[K]V) []K { return slices.Sorted(maps.Keys(m)) }
