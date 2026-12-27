package release

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/whaaaley/cadence/src/version"
	"github.com/whaaaley/motto/commit"
)

// tags holds the commit of every release tag.
type tags map[version.Version]string

// tagsOf reads lines of an id and a ref, where an annotated tag has a second line, ending in ^{}, with the commit it points at.
func tagsOf(list string) (tags, error) {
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

// refuseOlder refuses a commit that carries a release tag older than the newest.
func (t tags) refuseOlder(head string) error {
	newest, _ := t.newest()
	for v, id := range t {
		if id == head && v != newest {
			return fmt.Errorf("%s already is a release of this commit, and %s is newer", v, newest)
		}
	}
	return nil
}

// next gives the version that follows the newest release after these commits, and v0.1.0 when there is no release yet.
func (t tags) next(messages []string, stable bool) (version.Version, error) {
	v := version.Version{Minor: 1}
	if newest, at := t.newest(); at != "" {
		v = newest.Next(bump(messages))
	}
	if stable && v.Major == 0 {
		v = version.Version{Major: 1}
	}
	if _, _, err := version.Parse(v.String()); err != nil {
		return version.Version{}, err
	}
	return v, nil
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

// fitsModule refuses version 2 and later under a module path that doesn't end in that number.
func fitsModule(v version.Version, goMod string) error {
	if m, suffix := module.FindStringSubmatch(goMod), fmt.Sprintf("/v%d", v.Major); m == nil || !strings.HasSuffix(m[1], suffix) {
		return fmt.Errorf("%s needs the module path in go.mod, and every import of it, to end in %s", v, suffix)
	}
	return nil
}

// isOut reads what gh answered about the tag's release: whether it is a draft or a prerelease, or that there is none.
func isOut(tag, state string, err error) (bool, error) {
	switch {
	case err != nil && strings.Contains(err.Error(), "release not found"):
		return false, nil
	case err == nil && state != "false":
		return false, fmt.Errorf("%s is a draft or a prerelease on GitHub", tag)
	}
	return err == nil, err
}

// endedWith reports whether a command ran and ended with this code.
func endedWith(err error, code int) bool {
	var exit interface{ ExitCode() int }
	return errors.As(err, &exit) && exit.ExitCode() == code
}
