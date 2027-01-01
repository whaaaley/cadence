package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/whaaaley/cadence/src/release"
)

const page = `NAME
    cadence - number and publish releases from Conventional Commits

SYNOPSIS
    cadence next [--stable]
    cadence release [--stable]
    cadence --version
    cadence help

DESCRIPTION
    Cadence reads every commit since the newest release, the highest
    vX.Y.Z tag, and counts on from it: a breaking change raises the
    major version, a feat the minor and anything else the patch.
    Before 1.0.0 a breaking change raises the minor version instead.
    The first release is v0.1.0.

    next prints the version the commit checked out here would
    release. release publishes it on GitHub and prints it. When the
    commit is released already, both print that version, and release
    publishes nothing new.

    Where the repository has a remote and no release tag, next says
    on stderr that this clone may lack its tags.

OPTIONS
    --stable
        Make the next release of a 0.x project v1.0.0. It changes
        nothing from then on.

    --version, -v
        Print the version cadence was built at, such as v0.1.4, or
        (devel) for a build outside a release.

    help, --help
        Print this page.

ENVIRONMENT
    Only release reads these:
    GITHUB_ACTIONS, GITHUB_SHA, GITHUB_REF
        Set by GitHub Actions: release runs nowhere else, publishes
        only that commit, and looks for a newer one on that branch.
    GH_TOKEN
        What gh signs in to GitHub with.

EXIT STATUS
    0    the version was printed, and published by release
    2    cadence refused or failed, for the reason on stderr
`

func Run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	stop := func(reason, next string) int {
		fmt.Fprintf(stderr, "cadence: %s\nnext: %s\n", reason, next)
		return 2
	}
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help") {
		fmt.Fprint(stdout, page)
		return 0
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-v") {
		fmt.Fprintln(stdout, "cadence", version())
		return 0
	}
	stable := len(args) == 2 && args[1] == "--stable"
	if len(args) != 1 && !stable || !slices.Contains([]string{"next", "release"}, args[0]) {
		return stop("usage: cadence next|release [--stable] | cadence --version | cadence help", "run cadence help for the full usage")
	}
	r, err := release.Next(stable)
	if err != nil {
		return stop(err.Error(), "fix what the line above names, then run cadence again")
	}
	if args[0] == "release" {
		if getenv("GITHUB_ACTIONS") != "true" {
			return stop("release runs only in GitHub Actions", "push the commit, and let its workflow release it")
		}
		if sha := getenv("GITHUB_SHA"); sha != r.Head {
			return stop(fmt.Sprintf("GITHUB_SHA is %q, and the commit checked out here is %s", sha, r.Head), "check out the commit the workflow runs on")
		}
		if err := r.Publish(getenv("GITHUB_REF")); errors.Is(err, release.ErrNewerWorkflow) {
			return stop(err.Error(), "let the newer commit's run release these commits too, and if GitHub refuses that one, give the job contents: write")
		} else if err != nil {
			return stop(err.Error(), "run the workflow again, which finishes a release that stopped halfway")
		}
	} else if r.MayLackTags() {
		fmt.Fprintln(stderr, "cadence: no release tag here, so this is the first release. If it isn't, run git fetch --tags")
	}
	fmt.Fprintln(stdout, r.Version)
	return 0
}
