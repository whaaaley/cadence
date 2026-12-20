package release

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/whaaaley/edition/src/version"
	"github.com/whaaaley/motto/commit"
)

// Release is what the commit checked out here is, or would be, released as.
type Release struct {
	Version version.Version
	Head    string
	Tagged  bool   // this commit already carries the version's tag
	since   string // the range of commits it holds
}

func run(stdin, name string, args ...string) (string, error) {
	command := exec.Command(name, args...)
	var stdout, stderr bytes.Buffer
	command.Stdin, command.Stdout, command.Stderr = strings.NewReader(stdin), &stdout, &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSuffix(stdout.String(), "\n"), nil
}

func git(args ...string) (string, error) { return run("", "git", args...) }

// Next numbers the commit checked out here from every commit since the newest release, and refuses a history that may hide one.
func Next(stable bool) (Release, error) {
	shallow, err := git("rev-parse", "--is-shallow-repository")
	if err != nil {
		return Release{}, err
	}
	if shallow != "false" {
		return Release{}, errors.New("this clone is shallow, so it may lack the newest release")
	}
	head, err := git("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return Release{}, err
	}
	releases, err := tags()
	if err != nil {
		return Release{}, err
	}
	if len(releases) == 0 {
		return numbered(Release{Version: version.Version{Minor: 1}, Head: head, since: head}, stable)
	}
	newest := releases[len(releases)-1]
	tagged, err := git("rev-parse", "--verify", "refs/tags/"+newest.String()+"^{commit}")
	if err != nil {
		return Release{}, err
	}
	if tagged == head {
		since := head
		if len(releases) > 1 {
			since = "refs/tags/" + releases[len(releases)-2].String() + ".." + head
		}
		return Release{Version: newest, Head: head, Tagged: true, since: since}, nil
	}
	if _, err := git("merge-base", "--is-ancestor", tagged, head); err != nil {
		if exit := new(exec.ExitError); errors.As(err, &exit) && exit.ExitCode() == 1 {
			return Release{}, fmt.Errorf("%s, the newest release, is not in this commit's history", newest)
		}
		return Release{}, err
	}
	since := tagged + ".." + head
	// NUL is the one byte no message can hold.
	log, err := git("log", "--no-show-signature", "-z", "--format=%B", since)
	if err != nil {
		return Release{}, err
	}
	return numbered(Release{Version: newest.Next(bump(strings.Split(log, "\x00"))), Head: head, since: since}, stable)
}

func tags() ([]version.Version, error) {
	list, err := git("tag", "--list", "v*")
	if err != nil {
		return nil, err
	}
	var releases []version.Version
	for tag := range strings.Lines(list) {
		v, release, err := version.Parse(strings.TrimSuffix(tag, "\n"))
		if err != nil {
			return nil, err
		}
		if release {
			releases = append(releases, v)
		}
	}
	slices.SortFunc(releases, version.Compare)
	return releases, nil
}

func bump(messages []string) version.Bump {
	most := version.Patch
	for _, message := range messages {
		switch c, err := commit.Parse(message); {
		case err != nil:
		case c.Breaking:
			return version.Major
		case c.Is("feat"):
			most = version.Minor
		}
	}
	return most
}

var module = regexp.MustCompile(`(?m)^module\s+"?([^\s"]+)`)

// numbered applies --stable, then refuses a major version that nobody could install.
func numbered(r Release, stable bool) (Release, error) {
	if stable && r.Version.Major == 0 {
		r.Version = version.Version{Major: 1}
	}
	if r.Version.Major < 2 {
		return r, nil
	}
	text, err := os.ReadFile("go.mod")
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return Release{}, err
	}
	// Go finds version 2 and later only under a module path that ends in that number.
	if m, suffix := module.FindSubmatch(text), fmt.Sprintf("/v%d", r.Version.Major); m == nil || !strings.HasSuffix(string(m[1]), suffix) {
		return Release{}, fmt.Errorf("%s needs the module path in go.mod, and every import of it, to end in %s", r.Version, suffix)
	}
	return r, nil
}

// Publish releases r on GitHub. It creates the tag first, which GitHub refuses when the tag exists, so two runs never share a version.
func (r Release) Publish() error {
	tag := r.Version.String()
	if r.Tagged {
		if _, err := run("", "gh", "release", "view", tag); err == nil {
			return nil
		}
	} else if _, err := run("", "gh", "api", "repos/{owner}/{repo}/git/refs", "-f", "ref=refs/tags/"+tag, "-f", "sha="+r.Head); err != nil {
		return err
	}
	notes, err := git("log", "--no-show-signature", "--oneline", r.since)
	if err != nil {
		return err
	}
	_, err = run(notes, "gh", "release", "create", tag, "--verify-tag", "--title", "Release "+tag, "--notes-file", "-")
	return err
}
