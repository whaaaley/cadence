# Reference

[Start here](start.md)

Look things up here. To learn how to do something, see the pages listed in [Start here](start.md#what-next).

- [Commands](#commands)
- [Which version comes next](#which-version-comes-next)
- [Which tags count](#which-tags-count)
- [What a release holds](#what-a-release-holds)
- [Exit codes and refusals](#exit-codes-and-refusals)

## Commands

| Command | Does |
| --- | --- |
| `cadence next` | prints the version this commit would release |
| `cadence release` | releases this commit on GitHub, and prints its version |
| `cadence --version` | prints cadence's own version |
| `cadence help` | prints the help page |

`next` and `release` take `--stable`, which makes the next release of a 0.x project v1.0.0.

On a commit that is released already, both print its version, and `release` makes nothing new.

`cadence release` reads these:

| Variable | Holds |
| --- | --- |
| `GITHUB_ACTIONS`, `GITHUB_SHA`, `GITHUB_REF` | set by GitHub Actions; only that commit is released, and a newer one is looked for on that branch |
| `GH_TOKEN` | what [gh](https://cli.github.com/) signs in to GitHub with |

## Which version comes next

The first row that fits any commit since the newest release decides:

| Commit | Before v1.0.0 | From v1.0.0 on |
| --- | --- | --- |
| breaking change | minor | major |
| `feat` | minor | minor |
| anything else, a merge too | patch | patch |

With no release yet, it is v0.1.0, or v1.0.0 with `--stable`.

A clone made without its tags looks just like that. So where the repository has a remote and no release tag, `cadence next` adds one line on stderr, and prints and exits as before:

```
cadence: no release tag here, so this is the first release. If it isn't, run git fetch --tags
```

A breaking change has a `!` before the colon, or a `BREAKING CHANGE` footer. [Motto's reference](https://github.com/whaaaley/motto/blob/main/docs/reference.md#breaking-changes) says when a footer counts.

Use `feat` when you deprecate something. Semantic Versioning asks for a minor release there.

## Which tags count

Only tags like `v1.5.0` are releases. The highest one is the newest. Any other tag, such as `v1.5.0-beta`, is ignored.

## What a release holds

- The tag, on the commit the checks ran on.
- The title, `Release v1.5.0`.
- The notes: a list of the commits since the release before.

GitHub refuses a tag that exists, so two runs at the same moment can't release one version twice.

## Exit codes and refusals

| Exit code | Means |
| --- | --- |
| 0 | the version was printed, and released by `release` |
| 2 | cadence refused or failed, and says why |

Both commands refuse when:

- the clone is shallow
- the newest release isn't in this commit's history
- this commit has the tag of an older release
- a version number has more than nine digits
- the version is v2.0.0 or later, and the module path in `go.mod` doesn't end in its major number
- the arguments are wrong, or `git` fails

`cadence release` also refuses when:

- it runs outside GitHub Actions, or on another commit than `GITHUB_SHA`
- the release tags here and on GitHub differ
- this commit's release, or the one before, is a draft or a prerelease
- the release before has a tag and no release
- this commit's tag has no release, and its commits give another version
- GitHub refuses the tag or the release

Only that last one can leave something behind: the tag, when making the notes or the release fails after it. [Fix a refused release](fix-a-refused-release.md) says what to do about each.
