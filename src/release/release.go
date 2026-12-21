package release

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/whaaaley/cadence/src/version"
	"github.com/whaaaley/motto/commit"
)

// Release is what the commit checked out here is, or would be, released as.
type Release struct {
	Version version.Version
	Head    string
	tags    tags   // every release tag in this clone
	tagged  bool   // this commit already carries its tag
	commits string // the range it holds
	stable  bool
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
	local, err := readTags("for-each-ref", "--format=%(objectname)%09%(refname)%0a%(*objectname)%09%(refname)^{}", "refs/tags/v*")
	if err != nil {
		return Release{}, err
	}
	newest, at := local.newest()
	for v, id := range local {
		if id == head && v != newest {
			return Release{}, fmt.Errorf("%s already is a release of this commit, and %s is newer", v, newest)
		}
	}
	if at == head {
		return Release{Version: newest, Head: head, tags: local, tagged: true, stable: stable}, installable(newest, head)
	}
	return count(local, head, stable)
}

// tags holds the commit of every release tag.
type tags map[version.Version]string

// readTags reads lines of an id and a ref, where an annotated tag has a second line, ending in ^{}, with the commit it points at.
func readTags(args ...string) (tags, error) {
	list, err := git(args...)
	if err != nil {
		return nil, err
	}
	found := tags{}
	for line := range strings.SplitSeq(list, "\n") {
		id, ref, _ := strings.Cut(line, "\trefs/tags/")
		v, release, err := version.Parse(strings.TrimSuffix(ref, "^{}"))
		if err != nil {
			return nil, err
		}
		if release && id != "" {
			found[v] = id
		}
	}
	return found, nil
}

// newest gives no commit when there is no release.
func (t tags) newest() (version.Version, string) {
	if len(t) == 0 {
		return version.Version{}, ""
	}
	v := slices.MaxFunc(slices.Collect(maps.Keys(t)), version.Compare)
	return v, t[v]
}

// count numbers head from every commit since the newest of the releases given.
func count(releases tags, head string, stable bool) (Release, error) {
	r := Release{Version: version.Version{Minor: 1}, Head: head, tags: releases, commits: head, stable: stable}
	if newest, from := releases.newest(); from != "" {
		if _, err := git("merge-base", "--is-ancestor", from, head); err != nil {
			if exit := new(exec.ExitError); errors.As(err, &exit) && exit.ExitCode() == 1 {
				return Release{}, fmt.Errorf("%s, the newest release, is not in this commit's history", newest)
			}
			return Release{}, err
		}
		r.commits = from + ".." + head
		// NUL is the one byte no message can hold.
		log, err := git("log", "--no-show-signature", "--encoding=UTF-8", "-z", "--format=%B", r.commits)
		if err != nil {
			return Release{}, err
		}
		r.Version = newest.Next(bump(strings.Split(log, "\x00")))
	}
	if stable && r.Version.Major == 0 {
		r.Version = version.Version{Major: 1}
	}
	if _, _, err := version.Parse(r.Version.String()); err != nil {
		return Release{}, err
	}
	return r, installable(r.Version, head)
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

// installable refuses a major version nobody could install, since Go finds version 2 and later only under a module path that ends in that number.
func installable(v version.Version, head string) error {
	if v.Major < 2 {
		return nil
	}
	entry, err := git("ls-tree", "--full-tree", head, "go.mod")
	if entry == "" || err != nil {
		return err
	}
	text, err := git("cat-file", "blob", strings.Fields(entry)[2])
	if err != nil {
		return err
	}
	if m, suffix := module.FindStringSubmatch(text), fmt.Sprintf("/v%d", v.Major); m == nil || !strings.HasSuffix(m[1], suffix) {
		return fmt.Errorf("%s needs the module path in go.mod, and every import of it, to end in %s", v, suffix)
	}
	return nil
}

// published reports whether the tag has a release on GitHub, and refuses one that is not out yet.
func published(v version.Version) (bool, error) {
	tag := v.String()
	state, err := run("", "gh", "release", "view", tag, "--json", "isDraft,isPrerelease", "--jq", ".isDraft or .isPrerelease")
	switch {
	case err != nil && strings.Contains(err.Error(), "release not found"):
		return false, nil
	case err == nil && state != "false":
		return false, fmt.Errorf("%s is a draft or a prerelease on GitHub", tag)
	}
	return err == nil, err
}

// Publish releases r on GitHub, or finishes a release whose tag an earlier run made.
// It creates the tag first, which GitHub refuses when the tag exists, so two runs never share a version.
func (r Release) Publish() error {
	// This clone may have missed a release made after it, or hold a tag that GitHub does not.
	remote, err := readTags("ls-remote", "--tags", "origin", "v*")
	if err != nil {
		return err
	}
	if !maps.Equal(remote, r.tags) {
		newest, at := remote.newest()
		return fmt.Errorf("the release tags here are not origin's, whose newest is %s at %q", newest, at)
	}
	tag := r.Version.String()
	if r.tagged {
		if done, err := published(r.Version); done || err != nil {
			return err
		}
		delete(r.tags, r.Version)
		made, err := count(r.tags, r.Head, r.stable)
		if err != nil {
			return err
		}
		if made.Version != r.Version {
			return fmt.Errorf("%s has a tag and no release, and its commits give %s", tag, made.Version)
		}
		r.commits = made.commits
	}
	// The tag counted from could hide a breaking change if it is wrong and was never checked.
	if newest, at := r.tags.newest(); at != "" {
		if done, err := published(newest); err != nil {
			return err
		} else if !done {
			return fmt.Errorf("%s has a tag and no release, so its own workflow run has to finish first", newest)
		}
	}
	if !r.tagged {
		if _, err := run("", "gh", "api", "repos/{owner}/{repo}/git/refs", "-f", "ref=refs/tags/"+tag, "-f", "sha="+r.Head); err != nil {
			return err
		}
	}
	notes, err := git("log", "--no-show-signature", "--encoding=UTF-8", "--oneline", r.commits)
	if err != nil {
		return err
	}
	_, err = run(notes, "gh", "release", "create", tag, "--verify-tag", "--title", "Release "+tag, "--notes-file", "-")
	return err
}
