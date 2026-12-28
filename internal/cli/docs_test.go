package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	docLink    = regexp.MustCompile(`\]\(([^)#]+)(#[^)]*)?\)`)
	docCommand = regexp.MustCompile(`\bpeergate ((?:[a-z]+)(?: [a-z]+)?)((?: [^` + "`" + `\n|]*)?)`)
	docOption  = regexp.MustCompile(`(?:^|[\s\[])--([a-z][a-z-]*)`)
)

// userDocs returns the documents for the people who run peergate.
func userDocs(t *testing.T) map[string]string {
	t.Helper()
	docs := map[string]string{}
	root := filepath.Join("..", "..")
	add := func(path string) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		docs[path] = string(data)
	}
	add(filepath.Join(root, "README.md"))
	err := filepath.WalkDir(filepath.Join(root, "docs"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "history", "reports", "steps":
				return filepath.SkipDir
			}
			return nil
		}
		switch d.Name() {
		case "STATUS.md", "DECISIONS.md", "PROJECT.md":
			return nil
		}
		if filepath.Ext(path) == ".md" {
			add(path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return docs
}

func TestDocsHaveNoDeadLink(t *testing.T) {
	for path, text := range userDocs(t) {
		for _, m := range docLink.FindAllStringSubmatch(text, -1) {
			if strings.Contains(m[1], "://") {
				continue
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(path), m[1])); err != nil {
				t.Errorf("%s: dead link %s", path, m[1])
			}
		}
	}
}

// Every command in the documents exists, and its help names every option.
func TestDocsNameRealOptions(t *testing.T) {
	seen := 0
	for path, text := range userDocs(t) {
		text = strings.ReplaceAll(text, "\\\n", " ")
		for _, m := range docCommand.FindAllStringSubmatch(text, -1) {
			words := strings.Fields(m[1])
			options := docOption.FindAllStringSubmatch(m[2], -1)
			if _, ok := commands[words[0]]; !ok {
				if len(options) > 0 {
					t.Errorf("%s: unknown command in %q", path, m[0])
				}
				continue // a sentence about peergate
			}
			_, out, errOut := run(append(words, "--help")...)
			if !strings.Contains(out+errOut, "Usage") {
				_, out, errOut = run(words[0], "--help")
			}
			help := out + errOut
			for _, o := range options {
				seen++
				if !regexp.MustCompile(`(?m)(^|[\s\[|])--?` + o[1] + `\b`).MatchString(help) {
					t.Errorf("%s: %q: the help does not know --%s", path, strings.TrimSpace(m[0]), o[1])
				}
			}
		}
	}
	if seen < 30 {
		t.Errorf("found only %d options; does the test still work?", seen)
	}
}
