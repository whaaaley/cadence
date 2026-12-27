package release

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/whaaaley/cadence/src/version"
)

func v(major, minor, patch int) version.Version {
	return version.Version{Major: major, Minor: minor, Patch: patch}
}

func TestTagsOf(t *testing.T) {
	got, err := tagsOf("aaa\trefs/tags/v0.1.0\nbbb\trefs/tags/v0.2.0\nccc\trefs/tags/v0.2.0^{}\nddd\trefs/tags/v1.0.0-rc.1\n\trefs/tags/v0.1.0^{}")
	if want := (tags{v(0, 1, 0): "aaa", v(0, 2, 0): "ccc"}); err != nil || !maps.Equal(got, want) {
		t.Errorf("got %v and %v, want %v", got, err, want)
	}
	if got, err := tagsOf(""); err != nil || len(got) != 0 {
		t.Errorf("no tags gave %v and %v", got, err)
	}
	if _, err := tagsOf("aaa\trefs/tags/v1.0.1234567890"); err == nil {
		t.Error("a number too large was read")
	}
}

func TestRefuseOlder(t *testing.T) {
	made := tags{v(0, 9, 0): "old", v(0, 10, 0): "new"}
	for head, want := range map[string]string{"new": "", "other": "", "old": "v0.9.0 already is a release of this commit, and v0.10.0 is newer"} {
		if got := made.refuseOlder(head); (got == nil) != (want == "") || got != nil && got.Error() != want {
			t.Errorf("%s: got %v, want %q", head, got, want)
		}
	}
}

func TestNextVersion(t *testing.T) {
	for _, c := range []struct {
		made     tags
		messages []string
		stable   bool
		want     version.Version
	}{
		{nil, nil, false, v(0, 1, 0)},
		{nil, nil, true, v(1, 0, 0)},
		{tags{v(0, 9, 3): "a", v(0, 10, 3): "b"}, []string{"docs: a"}, false, v(0, 10, 4)},
		{tags{v(1, 2, 3): "a"}, []string{"fix: a", "feat: b", "words of no form"}, false, v(1, 3, 0)},
		{tags{v(1, 2, 3): "a"}, []string{"feat: a", "fix!: b", "feat: c"}, false, v(2, 0, 0)},
		{tags{v(0, 2, 3): "a"}, []string{"fix!: b"}, false, v(0, 3, 0)},
		{tags{v(0, 2, 3): "a"}, []string{"fix: b"}, true, v(1, 0, 0)},
		{tags{v(1, 2, 3): "a"}, []string{"fix: b"}, true, v(1, 2, 4)},
	} {
		if got, err := c.made.next(c.messages, c.stable); got != c.want || err != nil {
			t.Errorf("%v after %v, stable %v: got %s and %v, want %s", c.messages, c.made, c.stable, got, err, c.want)
		}
	}
	if _, err := (tags{v(0, 0, 999999999): "a"}).next([]string{"fix: b"}, false); err == nil {
		t.Error("a number too large was given")
	}
}

func TestFitsModule(t *testing.T) {
	for text, fits := range map[string]bool{
		"module example.com/a/v2\n\ngo 1.26\n":       true,
		"// a\nmodule \"example.com/a/v2\"\n":        true,
		"module example.com/a\n":                     false,
		"module example.com/a/v3\n":                  false,
		"go 1.26\n// module example.com/a/v2 gone\n": false,
	} {
		if err := fitsModule(v(2, 0, 0), text); (err == nil) != fits {
			t.Errorf("%q: got %v", text, err)
		}
	}
}

func TestIsOut(t *testing.T) {
	offline := errors.New("gh release: exit status 1: no network")
	for _, c := range []struct {
		state  string
		err    error
		out    bool
		reason string
	}{
		{"false", nil, true, ""},
		{"true", nil, false, "v0.1.0 is a draft or a prerelease on GitHub"},
		{"", nil, false, "v0.1.0 is a draft or a prerelease on GitHub"},
		{"", errors.New("gh release: exit status 1: release not found"), false, ""},
		{"", offline, false, offline.Error()},
	} {
		out, err := isOut("v0.1.0", c.state, c.err)
		if out != c.out || (err == nil) != (c.reason == "") || err != nil && err.Error() != c.reason {
			t.Errorf("%q and %v: got %v and %v", c.state, c.err, out, err)
		}
	}
}

type ended int

func (e ended) Error() string { return "ended" }
func (e ended) ExitCode() int { return int(e) }

func TestEndedWith(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{{fmt.Errorf("git: %w", ended(1)), true}, {fmt.Errorf("git: %w", ended(128)), false}, {errors.New("git isn't here"), false}} {
		if got := endedWith(c.err, 1); got != c.want {
			t.Errorf("%v: got %v", c.err, got)
		}
	}
}

func TestRunNamesWhatFailed(t *testing.T) {
	if _, err := run("", "git", "no-such-command"); err == nil || !strings.HasPrefix(err.Error(), "git no-such-command: exit status 1: ") || !endedWith(err, 1) {
		t.Errorf("got %v", err)
	}
	if _, err := run("", "no-such-program", "x"); err == nil || endedWith(err, 1) {
		t.Errorf("a program that isn't here gave %v", err)
	}
}
