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
	newest  string            // the newest release in this clone and its commit, as remote gives them
	earlier []version.Version // every release before this one
	commits string            // the range it holds
	tagged  bool              // this commit already carries its tag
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
	releases, err := tags()
	if err != nil {
		return Release{}, err
	}
	if len(releases) > 0 {
		newest := releases[len(releases)-1]
		tagged, err := commitOf(newest)
		if err != nil {
			return Release{}, err
		}
		if tagged == head {
			return Release{Version: newest, Head: head, newest: at(newest, head), earlier: releases[:len(releases)-1], tagged: true, stable: stable}, nil
		}
	}
	return count(releases, head, stable)
}

func at(v version.Version, id string) string { return v.String() + " at " + id }

func commitOf(v version.Version) (string, error) {
	return git("rev-parse", "--verify", "refs/tags/"+v.String()+"^{commit}")
}

// count numbers head from every commit since the newest of the releases given.
func count(releases []version.Version, head string, stable bool) (Release, error) {
	r := Release{Version: version.Version{Minor: 1}, Head: head, earlier: releases, commits: head, stable: stable}
	if len(releases) > 0 {
		newest := releases[len(releases)-1]
		from, err := commitOf(newest)
		if err != nil {
			return Release{}, err
		}
		if _, err := git("merge-base", "--is-ancestor", from, head); err != nil {
			if exit := new(exec.ExitError); errors.As(err, &exit) && exit.ExitCode() == 1 {
				return Release{}, fmt.Errorf("%s, the newest release, is not in this commit's history", newest)
			}
			return Release{}, err
		}
		r.newest, r.commits = at(newest, from), from+".."+head
		// NUL is the one byte no message can hold.
		log, err := git("log", "--no-show-signature", "-z", "--format=%B", r.commits)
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
	return r, installable(r.Version)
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

// installable refuses a major version nobody could install, since Go finds version 2 and later only under a module path that ends in that number.
func installable(v version.Version) error {
	if v.Major < 2 {
		return nil
	}
	text, err := os.ReadFile("go.mod")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if m, suffix := module.FindSubmatch(text), fmt.Sprintf("/v%d", v.Major); m == nil || !strings.HasSuffix(string(m[1]), suffix) {
		return fmt.Errorf("%s needs the module path in go.mod, and every import of it, to end in %s", v, suffix)
	}
	return nil
}

// remote asks origin itself for its newest release and that tag's commit, since this clone may have missed a release made after it.
func remote() (string, error) {
	list, err := git("ls-remote", "--tags", "origin", "v*")
	if err != nil {
		return "", err
	}
	var newest version.Version
	found := ""
	for line := range strings.SplitSeq(list, "\n") {
		id, ref, _ := strings.Cut(line, "\trefs/tags/")
		// An annotated tag is listed twice, the second time with ^{} and the commit it points at.
		v, release, err := version.Parse(strings.TrimSuffix(ref, "^{}"))
		if err != nil {
			return "", err
		}
		if release && version.Compare(v, newest) >= 0 {
			newest, found = v, at(v, id)
		}
	}
	return found, nil
}

// Publish releases r on GitHub, or finishes a release whose tag an earlier run made.
// It creates the tag first, which GitHub refuses when the tag exists, so two runs never share a version.
func (r Release) Publish() error {
	if newest, err := remote(); err != nil {
		return err
	} else if newest != r.newest {
		return fmt.Errorf("origin's newest release is %q, and this clone's is %q", newest, r.newest)
	}
	tag := r.Version.String()
	if r.tagged {
		if _, err := run("", "gh", "release", "view", tag); err == nil || !strings.Contains(err.Error(), "release not found") {
			return err
		}
		made, err := count(r.earlier, r.Head, r.stable)
		if err != nil {
			return err
		}
		if made.Version != r.Version {
			return fmt.Errorf("%s has a tag and no release, and its commits give %s", tag, made.Version)
		}
		r = made
	} else if _, err := run("", "gh", "api", "repos/{owner}/{repo}/git/refs", "-f", "ref=refs/tags/"+tag, "-f", "sha="+r.Head); err != nil {
		return err
	}
	notes, err := git("log", "--no-show-signature", "--oneline", r.commits)
	if err != nil {
		return err
	}
	_, err = run(notes, "gh", "release", "create", tag, "--verify-tag", "--title", "Release "+tag, "--notes-file", "-")
	return err
}
