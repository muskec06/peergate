package plan

import (
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const goodOrg = `version: 1
name: Test
overlay: 100.92.0.0/16
roles:
  admins:
access:
  all:
    from: [admins]
    to: ["site:*"]
    protocol: all
`

const goodSite = `name: One
tags: [solar]
lans:
  plant:
    cidr: 192.168.10.0/24
    devices:
      plc: 192.168.10.5
`

// load writes the files into a directory and loads it.
func load(t *testing.T, files map[string]string) (*Plan, []Problem) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, problems, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p, problems
}

func TestExample(t *testing.T) {
	p, problems, err := Load("../../examples/plan")
	if err != nil || len(problems) > 0 {
		t.Fatalf("problems %v, err %v", problems, err)
	}
	if p.Name != "Example Energy" || len(p.Roles) != 3 || len(p.Sites) != 2 || len(p.Access) != 3 {
		t.Errorf("plan %+v", p)
	}
	lan := p.Sites["konya"].LANs["plant"]
	if lan.CIDR != netip.MustParsePrefix("192.168.10.0/24") || lan.Virtual != netip.MustParsePrefix("10.200.1.0/24") ||
		lan.Devices["inverter-2"].Address != netip.MustParseAddr("192.168.10.12") {
		t.Errorf("LAN %+v", lan)
	}
	want := Rule{
		Description: "Web interfaces at the solar plants", From: []string{"engineers"}, To: []Target{{Tag: "solar"}},
		Protocol: "tcp", Ports: []PortRange{{80, 80}, {443, 443}, {8000, 8010}},
	}
	if got := p.Access["engineers-solar"]; !reflect.DeepEqual(got, want) {
		t.Errorf("rule %+v", got)
	}
}

func TestMistakes(t *testing.T) {
	const org, site = "organization.yaml", "sites/one.yaml"
	cases := map[string]struct {
		file, old, new string // replaced in the good file
		want           string // the first problem
	}{
		"unknown key":       {org, "name: Test", "name: Test\nnmae: x", `organization.yaml:3: error: unknown key "nmae"`},
		"key twice":         {org, "roles:", "name: x\nroles:", `organization.yaml:4: error: mapping key "name" already defined at line 2`},
		"not YAML":          {org, "roles:", "roles: [", "organization.yaml:"},
		"wrong kind":        {org, "[admins]", "{admins: 1}", "organization.yaml:8: error: wrong kind of value"},
		"version":           {org, "version: 1", "version: 2", "organization.yaml:1: error: version must be 1"},
		"no version":        {org, "version: 1\n", "", "organization.yaml: error: version must be 1"},
		"no name":           {org, "name: Test\n", "", "organization.yaml: error: name is missing"},
		"no overlay":        {org, "overlay: 100.92.0.0/16\n", "", "organization.yaml: error: overlay is missing"},
		"host bits":         {org, "100.92.0.0/16", "100.92.1.0/16", "organization.yaml:3: error: overlay: 100.92.1.0/16 has host bits set; the range is 100.92.0.0/16"},
		"IPv6":              {org, "100.92.0.0/16", "fd00::/8", "organization.yaml:3: error: overlay:"},
		"role name":         {org, "  admins:\n", "  Admins:\n  admins:\n", `organization.yaml:5: error: role "Admins": use`},
		"unknown role":      {org, "[admins]", "[admins, boss]", `organization.yaml:8: error: access rule all: there is no role "boss"`},
		"no source":         {org, "    from: [admins]\n", "", "organization.yaml:7: error: access rule all: from is missing"},
		"no target":         {org, `["site:*"]`, "[]", "organization.yaml:9: error: access rule all: to is missing"},
		"not a target":      {org, "site:*", "one", `organization.yaml:9: error: access rule all: "one" is not a target`},
		"all sites and LAN": {org, "site:*", "site:*/plant", "is not a target"},
		"unknown site":      {org, "site:*", "site:two", `there is no site "two"`},
		"unknown gateway":   {org, "site:*", "gateway:two", `there is no site "two"`},
		"unknown LAN":       {org, "site:*", "site:one/x", `site one has no LAN "x"`},
		"unknown device":    {org, "site:*", "site:one/plant/x", `LAN plant of site one has no device "x"`},
		"unknown tag":       {org, "site:*", "tag:wind", `no site has the tag "wind"`},
		"unknown target":    {org, "site:*", "role:boss", `there is no role "boss"`},
		"protocol":          {org, "protocol: all", "protocol: http", "organization.yaml:10: error: access rule all: protocol must be"},
		"ports of all":      {org, "protocol: all", "protocol: all\n    ports: [1]", "protocol all has no ports"},
		"port 0":            {org, "protocol: all", "protocol: tcp\n    ports: [80, 0]", `organization.yaml:11: error: access rule all: "0" is not a port`},
		"range":             {org, "protocol: all", "protocol: tcp\n    ports: [90-80]", `"90-80" is not a port`},
		"big port":          {org, "protocol: all", "protocol: tcp\n    ports: [65536]", `"65536" is not a port`},
		"site without name": {site, "name: One\n", "", "sites/one.yaml: error: name is missing"},
		"site without LAN":  {site, goodSite[strings.Index(goodSite, "lans"):], "", "sites/one.yaml: error: a site needs at least one LAN"},
		"LAN without range": {site, "    cidr: 192.168.10.0/24\n", "", "sites/one.yaml:4: error: cidr is missing"},
		"LAN range":         {site, "192.168.10.0/24", "192.168.10.0", `sites/one.yaml:5: error: cidr: "192.168.10.0" is not an IPv4 range`},
		"device address":    {site, "192.168.10.5", "192.168.10.500", `sites/one.yaml:7: error: device plc: "192.168.10.500" is not an IPv4 address`},
		"tag name":          {site, "[solar]", "[Solar Plant]", `sites/one.yaml:2: error: tag "Solar Plant"`},
		"empty site":        {site, goodSite, "", "sites/one.yaml: error: the file is empty"},
		"two documents":     {site, "name: One", "---\n---\nname: One", "sites/one.yaml"},
	}
	for name, tc := range cases {
		files := map[string]string{org: goodOrg, site: goodSite}
		changed := strings.Replace(files[tc.file], tc.old, tc.new, 1)
		if changed == files[tc.file] {
			t.Fatalf("%s: nothing replaced", name)
		}
		files[tc.file] = changed
		_, problems := load(t, files)
		if len(problems) == 0 || !strings.Contains(problems[0].String(), tc.want) || !HasErrors(problems) {
			t.Errorf("%s: problems %v\nwant %s", name, problems, tc.want)
		}
	}
}

func TestFiles(t *testing.T) {
	if _, problems := load(t, map[string]string{"organization.yaml": goodOrg, "sites/one.yaml": goodSite, "sites/.one.yaml.swp": "x"}); len(problems) > 0 {
		t.Errorf("good plan: %v", problems)
	}
	_, problems := load(t, map[string]string{"organization.yaml": goodOrg, "sites/one.yml": goodSite, "sites/Two.yaml": goodSite})
	if len(problems) != 2 || !strings.Contains(problems[0].String(), `site "Two"`) || !strings.Contains(problems[1].String(), "sites/one.yml: error: only files named") {
		t.Errorf("file names: %v", problems)
	}
	// A rule is not blamed for a site file that cannot be read.
	org := strings.Replace(goodOrg, "site:*", "site:one/plant", 1)
	_, problems = load(t, map[string]string{"organization.yaml": org, "sites/one.yaml": goodSite + "x: 1\n"})
	if len(problems) != 1 || !strings.Contains(problems[0].String(), "unknown key") {
		t.Errorf("broken site: %v", problems)
	}
	if _, _, err := Load(t.TempDir()); err == nil {
		t.Error("no plan in the directory: no error")
	}
}
