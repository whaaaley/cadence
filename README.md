<h1 align="center">cadence</h1>

<p align="center">
  <a href="https://github.com/whaaaley/cadence/actions/workflows/release.yaml"><img src="https://github.com/whaaaley/cadence/actions/workflows/release.yaml/badge.svg" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/whaaaley/cadence"><img src="https://pkg.go.dev/badge/github.com/whaaaley/cadence.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/MIT-blue" alt="License: MIT"></a>
</p>

**Push your work, and the next version numbers and releases itself.**

Cadence is a command-line tool that picks a project's next version number from its [Conventional Commits](https://www.conventionalcommits.org/) and publishes it as a GitHub release.

Run `cadence release` in GitHub Actions after the checks pass, and each push to the main branch becomes a release with the right number.

## Quick start

### Install

With [Go](https://go.dev/dl/) 1.21 or later, run:

```sh
go install github.com/whaaaley/cadence@latest
cadence --version
```

If the second line says `command not found`, add Go's bin folder, usually `~/go/bin`, to your `PATH`.

In GitHub Actions nothing needs installing: [Release from GitHub Actions](#release-from-github-actions) runs it.

### First run

In a clone whose commits are [Conventional Commits](https://www.conventionalcommits.org/), print the version the newest commit would release:

```sh
cadence next
# v0.3.0
```

It publishes nothing.
In a repository with no release yet it prints `v0.1.0`.

### Release from GitHub Actions

Cadence releases a project in any language, and the job sets up Go only to run cadence itself.
Add a `release` job beside the job that runs your checks, here named `check`, check out the whole history, set up Go, and run the version of cadence you want in the last step, as in this example:

```yaml
release:
  if: github.ref == 'refs/heads/main'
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
      run: go run github.com/whaaaley/cadence@v0.2.36 release
```

Keep the `if:` line, with your main branch in it, when the workflow can also be started by hand.
Without it, a run on another branch can release a commit that main doesn't hold, and cadence then refuses to release from main until main holds that commit too.

Keep `cancel-in-progress: false`, since a run cut short between the tag and the release leaves a tag with no release.
GitHub keeps one run waiting and replaces it when a newer push lands, whose release then holds all the commits that had been waiting until then.

Cadence runs `git`, and `cadence release` runs [gh](https://cli.github.com/), which GitHub's runners come with.

[Start here](docs/start.md) goes on from there, and leads to everything else cadence can do.

## Background

A version picked by hand gets forgotten or picked wrong.
A version kept in a file has to be edited in the commit it describes.
The commits already say what changed, so cadence reads the number from them.

A release can't be taken back, since package mirrors keep every version they have seen.
So cadence refuses to publish whenever the history might hide a newer release, and never moves or reuses a tag.

Cadence reads commits with the parser of [motto](https://github.com/whaaaley/motto), which checks each commit as it is written, so the two never disagree on what a commit says.

## Usage

`cadence help` prints this page, and `cadence --help` prints the same.

```
NAME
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
```

## What it does

### Picking the number

The newest release is the highest tag of the form `vX.Y.Z`; any other tag, such as a prerelease's, is ignored.
Cadence reads every commit after it:

```
The commits hold   Before 1.0.0  From 1.0.0 on
a breaking change  minor         major
a feat             minor         minor
anything else      patch         patch
```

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
GitHub refuses to create a tag that exists, so two runs that start at the same moment can't publish one version twice.

Running it again on a released commit publishes nothing and prints the same version.
An earlier run may have made the tag and stopped before the release.

Running it again then makes the release, once it finds that the commits still give that version and that the release before it is published.
A job that adds files to the release should likewise skip the files already there, and replace one whose upload never finished.

### Refusals

Cadence exits 2 and says why whenever it cannot number or publish a release safely, such as from a shallow clone or a commit outside the newest release's history.

It refuses before it creates anything, except when writing the notes or creating the release fails after the tag is pushed, which leaves the tag for a rerun to finish.

[Fix a refused release](docs/fix-a-refused-release.md) says what to do about each message, and [the reference](docs/reference.md#exit-codes-and-refusals) lists every case.

## Performance

`scripts/bench` times cadence's newest tag against [svu](https://github.com/caarlos0/svu) and [git-cliff](https://git-cliff.org/), and takes both programs as paths:

```sh
BENCH_RUNS=100 scripts/bench "$(command -v svu)" "$(command -v git-cliff)"
```

It needs [hyperfine](https://github.com/sharkdp/hyperfine) and GNU time, which macOS names `gtime`.
It refuses to start while the one-minute load is above 1.5, unless `BENCH_ANY_LOAD=1` is set.

### Time

<img src="assets/results-time.svg" width="100%" alt="Time of cadence, svu and git-cliff to name the next version">

Each tool names the next version of one repository, 100 times in turn, after three rounds that are not counted, and must print v0.2.0 every time.
The repository holds 1,000 commits, with its last release on the 900th.

The median is 4.4 ms for cadence, 7.1 ms for svu and 74 ms for git-cliff.
Time and memory were measured on December 30, 2026, with cadence v0.2.40.

### Memory

<img src="assets/results-memory.svg" width="100%" alt="Peak memory of cadence, svu and git-cliff naming the next version">

Memory is the peak of the largest process in one run, any `git` it starts included: 4.6 MiB for cadence, 10.3 MiB for svu and 18.3 MiB for git-cliff.
On Linux, it is read with 2 MiB huge pages turned off, since one more or less would move a peak by 2 MiB.

### Size

<img src="assets/results-size.svg" width="100%" alt="Lines of code of cadence, svu and git-cliff">

The chart counts the Go code of cadence and svu and the Rust code of git-cliff, without tests, blanks, comments or generated code.
[Stave](https://github.com/whaaaley/stave) draws the charts from `charts.json`, and `stave count` counts the lines again.

## Compared with others

[Svu](https://github.com/caarlos0/svu) and [git-cliff](https://git-cliff.org/) also pick the next version from Conventional Commits.
The table compares `cadence next` with `svu next` and `git-cliff --bumped-version` at their defaults, and `scripts/compared` tries its rows:

```
Since the last release            Cadence  svu                     git-cliff
Only a fix                        patch    patch                   patch
Only documentation                patch    no new version          patch
A feature                         minor    minor                   minor
A breaking change before 1.0.0    minor    major, minor with --v0  major
A breaking change from 1.0.0 on   major    major                   major
No release yet                    v0.1.0   v0.1.0                  0.1.0
A shallow clone with no tags      refused  v0.0.1                  0.1.0
The newest tag on another branch  refused  a patch after that tag  a patch after this branch's
```

Cadence also publishes the release on GitHub, with `cadence release`.
Choose svu when another tool publishes the release, and git-cliff when the project keeps a changelog file.

## Project structure

```
main.go                     entry point
src/
  cli/                      the command, its usage page and its exit codes
  release/                  reads the history, picks the version and publishes it
  version/                  reads, orders and raises version numbers
bench/                      the program scripts/bench times the three tools with
docs/
  start.md                  a first version number
  release-on-github.md      the job to copy, and v1.0.0
  fix-a-refused-release.md  what to do about each message
  reference.md              commands, how the number is picked, and refusals
SKILL.md                    rules for coding agents that set up or read releases
AGENTS.md                   links to this README, for coding agents
CLAUDE.md                   links to this README, for Claude Code
.canon/                     cadence's rules, checked by canon
.canon-shared/              the canon rules shared word for word with the sibling projects
.hooks/                     the maintainer's Git hooks
.parity/                    which files cadence keeps in step with its sibling projects
countersign.toml            the checks and hooks only the maintainer may approve changes to
.gitattributes              checks every text file out with LF line endings, on every platform
charts.json                 the numbers behind each chart, from which stave draws it
assets/
  results-time.svg          the time chart above
  results-memory.svg        the memory chart above
  results-size.svg          the lines-of-code chart above
scripts/
  check                     runs the lint, test and rule checks
  bench                     times cadence against svu and git-cliff
  compared                  tries each row of the comparison table
.github/workflows/          the checks, and the release of main after them
```

## Testing instructions

Run each check from the repository's root:

```sh
scripts/check lint       # gofmt, go vet on each system, exhaustive, dogtag, and the charts
scripts/check test       # go test ./..., on real repositories in temporary folders
scripts/check cov        # go test -cover ./..., each package's share
scripts/check decisions  # canon's rules in .canon/
scripts/check github     # the page on GitHub, with gh
```

When `lint` names a chart, it no longer shows what `charts.json` says or how many lines the files have: `go run github.com/whaaaley/stave@v0.1.2 count` draws it again.
[Dogtag](https://whaaaley.github.io/dogtag/) holds each name to Conventional Files, and `scripts/check lint` runs it: `go run github.com/whaaaley/dogtag@v0.5.0`.

In the tests a script stands in for `gh`, so none reaches GitHub.
[Canon](https://github.com/whaaaley/canon) is a separate tool, and has to be installed.
A GitHub page passes with a description of 115 to 140 characters, a website, at least five topics including `go`, and the README's badge block.

## Releases

Each push to `main` runs `.github/workflows/release.yaml`, which lets cadence release itself.

## Code style

Cadence is Go with one dependency, motto's parser, and its code is kept to `gofmt` and `go vet`.

## Unsupported

These were left out on purpose:

- **Changelog files.** The release notes list the commits, and a file would need its own commit each time.
- **Prereleases, and several versions in one repository.** Nothing cadence is built for needs them.
- **A config file.** The commits decide the number, and `--stable` is the one choice left.

## Common issues

### A newer release exists

```
cadence: v1.5.0, the newest release, is not in this commit's history
next: fix what the line above names, then run cadence again
```

**Why:** The newest release was made from a later commit or from another branch, so counting on from this commit could give a number that is taken.

**Fix:** Run the workflow of main's newest commit, whose history holds that release.

### Two releases ran at once

```
cadence: the release tags here are not origin's, whose newest is v1.5.0 at "229aa15e0e838ee5a488690bb14f5b9a9e883101"
next: run the workflow again, which finishes a release that stopped halfway
```

**Why:** Another run made or removed a release tag after this one had fetched the tags.

**Fix:** Run the workflow of main's newest commit, which fetches the tags anew.

### A release stopped halfway

```
cadence: v1.5.0 has a tag and no release, so its own workflow run has to finish first
next: run the workflow again, which finishes a release that stopped halfway
```

**Why:** The run for `v1.5.0` made its tag, then failed before it made the release.

**Fix:** Find the run of the tagged commit, run that one again, and then this one:

```sh
gh run list --workflow release.yaml --commit "$(git rev-parse 'v1.5.0^{commit}')"
gh run rerun <id>
```

## License

Cadence is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
