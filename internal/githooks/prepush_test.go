// Package githooks holds the tests of the shell logic in .githooks. It has no
// code of its own.
package githooks

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// bashFor returns a bash that can source the hook library, or skips. On
// Windows the bash that ships with Git is tried before whatever "bash" is on
// PATH, which can be the WSL launcher.
func bashFor(t *testing.T) string {
	t.Helper()
	var candidates []string
	if runtime.GOOS == "windows" {
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432"), os.Getenv("LocalAppData") + `\Programs`} {
			if root != "" {
				candidates = append(candidates, filepath.Join(root, "Git", "bin", "bash.exe"))
			}
		}
	}
	if p, err := exec.LookPath("bash"); err == nil {
		candidates = append(candidates, p)
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err != nil {
			continue
		}
		if out, err := run(c, "echo ok"); err == nil && strings.TrimSpace(out) == "ok" {
			return c
		}
	}
	t.Skip("no usable bash on this machine; the hook logic in .githooks/lib-version.sh was not tested")
	return ""
}

func run(bash, script string, args ...string) (string, error) {
	cmd := exec.Command(bash, append([]string{"-c", script, "_"}, args...)...)
	cmd.Dir = filepath.Join("..", "..") // the repository root
	out, err := cmd.CombinedOutput()
	return string(out), err
}

const lib = `. .githooks/lib-version.sh; `

func TestVersionAhead(t *testing.T) {
	bash := bashFor(t)
	// version_ahead <a> <b>: exit 0 when a is ahead of b, 1 when equal or behind, 2 when not a version.
	cases := []struct {
		a, b string
		want int
	}{
		{"0.4.0", "v0.3.0", 0},
		{"0.4.0", "v0.4.0", 1},
		{"0.4.0", "v0.4.1", 1},
		{"0.10.0", "v0.9.0", 0}, // numeric, not lexical
		{"0.9.0", "v0.10.0", 1},
		{"1.0.0", "v0.99.99", 0},
		{"0.4.1", "v0.4.0", 0},
		{"v0.4.0", "0.4.0", 1},      // a leading v on either side is ignored
		{"0.4.0", "v0.4.0-rc.1", 0}, // a release is ahead of its own prerelease
		{"0.4.0-rc.1", "v0.4.0", 1},
		{"0.4.0-rc.2", "v0.4.0-rc.1", 0},
		{"0.4.0-rc.10", "v0.4.0-rc.9", 0},
		{"0.4.0-rc", "v0.4.0-rc.1", 1}, // a shorter prerelease sorts first
		{"0.4.0-1", "v0.4.0-alpha", 1}, // numeric identifiers sort before alphanumeric ones
		{"0.4.0-beta", "v0.4.0-alpha", 0},
		{"0.4.0+build.5", "v0.4.0", 1}, // build metadata is ignored
		{"0.5.0", "v0.4.0-rc.1", 0},
		{"0.4", "v0.3.0", 2},
		{"", "v0.3.0", 2},
		{"0.4.0", "latest", 2},
		{"01.4.0", "v0.3.0", 2},
	}
	for _, c := range cases {
		_, err := run(bash, lib+`version_ahead "$1" "$2"`, c.a, c.b)
		got := 0
		if ee, ok := err.(*exec.ExitError); ok {
			got = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("version_ahead %q %q exited %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestNewestVersionIgnoresWhatIsNotAVersion(t *testing.T) {
	bash := bashFor(t)
	out, err := run(bash, lib+`newest_version "$@"`, "v0.2.0", "v0.10.0", "v0.9.0", "vnext", "v1", "v0.10.0-rc.1")
	if err != nil {
		t.Fatal(err, out)
	}
	if got := strings.TrimSpace(out); got != "v0.10.0" {
		t.Errorf("newest_version = %q, want v0.10.0", got)
	}
	out, _ = run(bash, lib+`newest_version`)
	if strings.TrimSpace(out) != "" {
		t.Errorf("newest_version of nothing = %q, want empty", out)
	}
}

func TestPrepushMode(t *testing.T) {
	bash := bashFor(t)
	cases := []struct {
		name    string
		version string
		tags    []string
		mode    string // first word of the answer; "" when the call must fail
		reason  string // text the reason must contain
	}{
		{"version bumped past the last release", "0.4.0\n", []string{"v0.2.0", "v0.3.0"}, "dev", "0.4.0 is ahead of the newest tag v0.3.0"},
		{"version is the last release", "0.3.0\n", []string{"v0.2.0", "v0.3.0"}, "published", "0.3.0 is not ahead of the newest tag v0.3.0"},
		{"version behind the last release", "0.2.5", []string{"v0.3.0"}, "published", "not ahead of the newest tag v0.3.0"},
		{"tags in no order, 0.10 is newer than 0.9", "0.10.0", []string{"v0.9.0", "v0.10.0", "v0.2.0"}, "published", "newest tag v0.10.0"},
		{"a prerelease tag is behind its release", "0.4.0", []string{"v0.3.0", "v0.4.0-rc.1"}, "dev", "ahead of the newest tag v0.4.0-rc.1"},
		{"no tag at all", "0.1.0", nil, "dev", "no v* tag exists yet"},
		{"tags that are not versions are ignored", "0.4.0", []string{"v0.3.0", "vnext"}, "dev", "newest tag v0.3.0"},
		{"VERSION is not a version", "next", []string{"v0.3.0"}, "", "VERSION holds \"next\""},
		{"VERSION is empty", "", []string{"v0.3.0"}, "", "VERSION holds \"\""},
	}
	for _, c := range cases {
		out, err := run(bash, lib+`prepush_mode "$@"`, append([]string{c.version}, c.tags...)...)
		out = strings.TrimSpace(out)
		if c.mode == "" {
			if err == nil || !strings.Contains(out, c.reason) {
				t.Errorf("%s: err = %v, output %q; want a failure that says %q", c.name, err, out, c.reason)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v: %s", c.name, err, out)
			continue
		}
		if !strings.HasPrefix(out, c.mode+" ") || !strings.Contains(out, c.reason) {
			t.Errorf("%s: got %q, want mode %q and %q", c.name, out, c.mode, c.reason)
		}
	}
}
