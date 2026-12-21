<h1 align="center">cadence</h1>

<p align="center">
  <a href="https://github.com/whaaaley/cadence/actions/workflows/release.yaml"><img src="https://github.com/whaaaley/cadence/actions/workflows/release.yaml/badge.svg" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/whaaaley/cadence"><img src="https://pkg.go.dev/badge/github.com/whaaaley/cadence.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

Cadence is a command-line tool that picks a project's next version number from its [Conventional Commits](https://www.conventionalcommits.org/) and publishes it as a GitHub release.

```sh
cadence next
# v0.3.0
```

Run `cadence release` in GitHub Actions after the checks pass, and each push to the main branch becomes a release with the right number.

## Background

A version picked by hand gets forgotten or picked wrong.
A version kept in a file has to be edited in the commit it describes.
The commits already say what changed, so cadence reads the number from them.

A release can't be taken back, since package mirrors keep every version they have seen.
Cadence therefore refuses to publish whenever the history in front of it might be hiding a newer release, and it never moves or reuses a tag.

Cadence reads commits with the parser of [motto](https://github.com/whaaaley/motto), which checks each commit as it is written, so the two never disagree on what a commit says.

## Install

In GitHub Actions nothing needs installing.
Add a `release` job beside the job that runs your checks, here named `check`, check out the whole history, set up Go, and run the version you want:

```yaml
release:
  needs: check
  concurrency:
    group: release
    cancel-in-progress: false
  runs-on: ubuntu-latest
  permissions:
    contents: write
  steps:
    - uses: actions/checkout@v6
      with:
        fetch-depth: 0
    - uses: actions/setup-go@v7
      with:
        go-version: stable
    - env:
        GH_TOKEN: ${{ github.token }}
      run: go run github.com/whaaaley/cadence@v0.1.2 release
```

Keep `cancel-in-progress: false`, since a run cut short between the tag and the release leaves a tag with no release.
GitHub keeps one run waiting and replaces it when a newer push lands, whose release then holds the commits of both.

To run `cadence next` on your own machine, install it with the Go version listed in [go.mod](go.mod), or later:

```sh
go install github.com/whaaaley/cadence@latest
```

Cadence runs `git`, and `cadence release` runs [gh](https://cli.github.com/), which GitHub's runners come with.

## Usage

`cadence help` prints this page, and `cadence --help` prints the same.

```
NAME
    cadence - number and publish releases from Conventional Commits

SYNOPSIS
    cadence next [--stable]
    cadence release [--stable]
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

OPTIONS
    --stable
        Make the next release of a 0.x project v1.0.0. It changes
        nothing from then on.

    help, --help
        Print this page.

ENVIRONMENT
    Only release reads these:
    GITHUB_ACTIONS, GITHUB_SHA
        Set by GitHub Actions: release runs nowhere else, and
        publishes only that commit.
    GH_TOKEN
        What gh signs in to GitHub with.

EXIT STATUS
    0    the version was printed, and published by release
    2    cadence refused or failed, for the reason on stderr
```

## What it does

### Picking the number

The newest release is the highest tag of the form `vX.Y.Z`; any other tag, such as a prerelease's, is ignored.
Cadence reads every commit after it:

| The commits hold | Before 1.0.0 | From 1.0.0 on |
|---|---|---|
| a breaking change | minor | major |
| a `feat` | minor | minor |
| anything else | patch | patch |

The first row that applies decides, however many commits there are.
A breaking change is a `!` before the colon or a `BREAKING CHANGE` footer.
Mark something deprecated in a `feat`, since Semantic Versioning asks for a minor release and Conventional Commits has no type for it.
A commit that is not a Conventional Commit, such as a merge, counts as anything else.
With no release yet, the first is v0.1.0.

Once a project is ready to promise that only a major release breaks its users, pass `--stable`, which makes the next release v1.0.0.
It changes nothing from then on, so it can stay in the workflow.

### Publishing it

`cadence release` creates the tag through GitHub's API, on the commit the checks ran on.
It then creates the release, whose notes list the commits it holds.
GitHub refuses to create a tag that exists, so two runs at once can't publish one version twice.

Running it again on a released commit publishes nothing and prints the same version.
An earlier run may have made the tag and stopped before the release.
Running it again then makes the release, once it finds that the commits still give that version and that the release before it is published.
A job that adds files to the release should likewise skip the files already there, and replace one whose upload never finished.

### Refusals

Cadence exits 2, publishes nothing and says why when:

- the clone is shallow, so it may lack the newest release;
- the newest release is not in this commit's history, so the commit is older or on another branch;
- this commit has the tag of a release older than the newest, since one commit gets one version;
- a number in a release's tag, or in the next one, has more than nine digits;
- the version would be v2.0.0 or later and the module path in the commit's top-level `go.mod` does not end in that major version, without which Go could not install it;
- the arguments are wrong, or `git` fails.

`cadence release` also refuses when:

- it runs outside GitHub Actions, or `GITHUB_SHA` is not the commit checked out;
- the release tags on GitHub and in the clone differ, in version or in commit;
- this commit's release on GitHub, or the one it counts from, is a draft or a prerelease;
- the newest tag on an earlier commit has no release, so that commit's own run has to finish it first;
- this commit's tag has no release, and its commits give another version;
- GitHub refuses the tag or the release.

## Performance

### Size

<img src="results-size.svg" width="100%" alt="Lines of code of cadence">

The chart counts cadence's own Go code, tests included, without blanks, comments or generated code.
`scripts/loc.sh` draws it again from the tracked files.

## Project structure

```
main.go                       entry point
src/
  cli/                        the command, its usage page and its exit codes
  release/                    reads the history, picks the version and publishes it
  version/                    reads, orders and raises version numbers
SKILL.md                      rules for coding agents that set up or read releases
AGENTS.md, CLAUDE.md          links to this README, for coding agents
.canon/                       cadence's rules, checked by canon
.hooks/                       the maintainer's Git hooks
.parity/                      which files cadence keeps in step with its sibling projects
.gitattributes                checks every text file out with LF line endings, on every platform
results-size.svg              the lines-of-code chart above
scripts/
  check                       runs the lint, test and rule checks
  loc.sh                      draws results-size.svg
.github/
  workflows/                  runs the checks, and releases main once they pass
```

## Testing instructions

Run each check from the repository's root:

- `scripts/check lint` checks formatting with `gofmt`, runs `go vet ./...` for Linux, macOS and Windows, and fails when `results-size.svg` shows a different line count from the tracked files.
- `scripts/check test` runs `go test ./...`, which builds real repositories in temporary folders and stands a script in for `gh`, so no test reaches GitHub.
- `scripts/check decisions` runs [canon](https://github.com/whaaaley/canon) on the rules in `.canon/`.
- `scripts/check github` checks the GitHub page with `gh`: a description of 115 to 140 characters, a website, at least five topics including `go`, and the README's badge block.

## Releases

Each push to `main` runs `.github/workflows/release.yaml`, which releases cadence with its own source once the checks pass.

## Code style

Cadence is Go with one dependency, motto's parser, and its code is kept to `gofmt` and `go vet`.

## Unsupported

These were left out on purpose:

- **Changelog files.** The release notes list the commits, and a file would need a commit of its own for each release.
- **Prereleases, and several versions in one repository.** Nothing cadence is built for needs them.
- **A config file.** The commits decide the number, and `--stable` is the one choice left.

## Common issues

**`this clone is shallow`.** `actions/checkout` fetches one commit by default; set `fetch-depth: 0`.

**`v1.5.0, the newest release, is not in this commit's history`.** A newer commit was released before this run got to it, or the release was made from another branch. Run the workflow on the newest commit of the main branch.

**`the release tags here are not origin's`.** Another run released something after this clone was made, or the clone lacks a tag. Run the workflow again on the newest commit.

**`v1.5.0 has a tag and no release, so its own workflow run has to finish first`.** A run stopped between the tag and the release. Run that commit's workflow again, then this one.

**`gh api: exit status 1` with `Reference already exists`.** The tag was made after this clone was. Run the workflow again, which fetches it.

## License

Cadence is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
