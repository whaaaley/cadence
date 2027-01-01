package release

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/whaaaley/cadence/src/version"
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

func git(args ...string) (string, error) { return run("", "git", args...) }

// Next numbers the commit checked out here from every commit since the newest release, and refuses a history that may hide one.
func Next(stable bool) (Release, error) {
	// Starting Git is what takes cadence's time, so the tags are read beside the commit.
	var local tags
	var tagsErr error
	read := make(chan struct{})
	go func() {
		defer close(read)
		local, tagsErr = readTags("for-each-ref", "--format=%(objectname)%09%(refname)%0a%(*objectname)%09%(refname)^{}", "refs/tags/v*")
	}()
	clone, err := git("rev-parse", "--is-shallow-repository", "--verify", "HEAD^{commit}")
	<-read
	if err := cmp.Or(err, tagsErr); err != nil {
		return Release{}, err
	}
	shallow, head, _ := strings.Cut(clone, "\n")
	if shallow != "false" {
		return Release{}, errors.New("this clone is shallow, so it may lack the newest release: set fetch-depth: 0 for actions/checkout, or run git fetch --unshallow")
	}
	newest, at := local.newest()
	if err := local.refuseOlder(head); err != nil {
		return Release{}, err
	}
	if at == head {
		return Release{Version: newest, Head: head, tags: local, tagged: true, stable: stable}, installable(newest, head)
	}
	return count(local, head, stable)
}

// MayLackTags reports whether no release tag is here though the repository has a remote, whose tags this clone may have been made without.
// It only advises, so where Git can't list the remotes it reports nothing, and the version stands.
func (r Release) MayLackTags() bool {
	if len(r.tags) > 0 {
		return false
	}
	remotes, err := git("remote")
	return err == nil && remotes != ""
}

// readTags reads the release tags that a Git command lists.
func readTags(args ...string) (tags, error) {
	list, err := git(args...)
	if err != nil {
		return nil, err
	}
	return tagsOf(list)
}

// count numbers head from every commit since the newest of the releases given.
func count(releases tags, head string, stable bool) (Release, error) {
	r := Release{Head: head, tags: releases, commits: head, stable: stable}
	var messages []string
	if newest, from := releases.newest(); from != "" {
		r.commits = from + ".." + head
		// NUL is the one byte no message can hold. The release is in this history when it is one of the commits, marked -, that the range starts from.
		log, err := git("log", "--no-show-signature", "--encoding=UTF-8", "-z", "--boundary", "--format=%m%H%B", r.commits)
		if err != nil {
			return Release{}, err
		}
		counted := false
		for entry := range strings.SplitSeq(strings.TrimSuffix(log, "\x00"), "\x00") {
			if message, after := strings.CutPrefix(entry, ">"); after {
				messages = append(messages, message[len(head):])
			}
			counted = counted || strings.HasPrefix(entry, "-"+from)
		}
		if !counted {
			return Release{}, fmt.Errorf("%s, the newest release, is not in this commit's history", newest)
		}
	}
	var err error
	if r.Version, err = releases.next(messages, stable); err != nil {
		return Release{}, err
	}
	return r, installable(r.Version, head)
}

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
	return fitsModule(v, text)
}

// published reports whether the tag has a release on GitHub, and refuses one that is not out yet.
func published(v version.Version) (bool, error) {
	tag := v.String()
	state, err := run("", "gh", "release", "view", tag, "--json", "isDraft,isPrerelease", "--jq", ".isDraft or .isPrerelease")
	return isOut(tag, state, err)
}

// ErrNewerWorkflow says why GitHub refuses a tag that needs nothing: the newer commit's run releases what this one would have.
var ErrNewerWorkflow = errors.New("GitHub refuses this tag, since a newer commit changed .github/workflows")

// workflowsChangedSince reports whether ref, the branch that is released, is ahead of r on origin with other workflow files, which a workflow's token may not tag past.
// It only explains a refusal, so where Git can't tell it reports false, and GitHub's own words stand.
func (r Release) workflowsChangedSince(ref string) bool {
	if _, err := git("fetch", "--quiet", "--no-tags", "origin", ref); err != nil {
		return false
	}
	if _, err := git("merge-base", "--is-ancestor", r.Head, "FETCH_HEAD"); err != nil {
		return false
	}
	changed, err := git("diff", "--name-only", r.Head, "FETCH_HEAD", "--", ":/.github/workflows")
	return err == nil && changed != ""
}

// Publish releases r, the commit a run for ref checked out, on GitHub, or finishes a release whose tag an earlier run made.
// It creates the tag first, which GitHub refuses when the tag exists, so two runs never share a version.
func (r Release) Publish(ref string) error {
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
			if strings.Contains(err.Error(), "Resource not accessible by integration") && r.workflowsChangedSince(ref) {
				return ErrNewerWorkflow
			}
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
