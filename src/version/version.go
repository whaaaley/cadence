package version

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
)

type Version struct{ Major, Minor, Patch int }

type Bump int

const (
	Patch Bump = iota
	Minor
	Major
)

var form = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Parse reads a release's tag, and reports false for any other tag, such as a prerelease's.
// It refuses a number past nine digits, since counting on from it could wrap around.
func Parse(tag string) (v Version, release bool, err error) {
	m := form.FindStringSubmatch(tag)
	if m == nil {
		return v, false, nil
	}
	for i, part := range []*int{&v.Major, &v.Minor, &v.Patch} {
		if len(m[i+1]) > 9 {
			return v, true, fmt.Errorf("%s has a number too large to count on from", tag)
		}
		*part, _ = strconv.Atoi(m[i+1]) // at most nine digits, as checked above
	}
	return v, true, nil
}

func (v Version) String() string { return fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch) }

func Compare(a, b Version) int {
	return cmp.Or(cmp.Compare(a.Major, b.Major), cmp.Compare(a.Minor, b.Minor), cmp.Compare(a.Patch, b.Patch))
}

// Next counts on from v. Before 1.0.0 a breaking change raises the minor, as Semantic Versioning allows while a project is settling.
func (v Version) Next(bump Bump) Version {
	if v.Major == 0 {
		bump = min(bump, Minor)
	}
	switch bump {
	case Major:
		v = Version{v.Major + 1, 0, 0}
	case Minor:
		v = Version{v.Major, v.Minor + 1, 0}
	case Patch:
		v.Patch++
	}
	return v
}
