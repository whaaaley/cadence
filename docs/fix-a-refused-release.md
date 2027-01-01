# Fix a refused release

[Start here](start.md)

Cadence stops when a release could get the wrong number. It says why, and what to do:

```
cadence: this clone is shallow, so it may lack the newest release: set fetch-depth: 0 for actions/checkout, or run git fetch --unshallow
next: fix what the line above names, then run cadence again
```

Find your message below. `v1.5.0` stands for your version.

## Messages from any command

| Message | Do this |
| --- | --- |
| `this clone is shallow, so it may lack the newest release` | set `fetch-depth: 0` for `actions/checkout`, or run `git fetch --unshallow` |
| `v1.5.0, the newest release, is not in this commit's history` | run the workflow on main's newest commit; this one is older, or on another branch |
| `v1.4.0 already is a release of this commit, and v1.5.0 is newer` | release a newer commit |
| `v2.0.0 needs the module path in go.mod … to end in /v2` | [change the module path](#a-go-project-goes-to-v2) |
| `… has a number too large to count on from` | a number in a release tag has more than nine digits, which cadence never counts on from |

## Messages from cadence release

| Message | Do this |
| --- | --- |
| `release runs only in GitHub Actions` | push the commit, and let its workflow release it |
| `GITHUB_SHA is …, and the commit checked out here is …` | check out the commit the workflow runs on |
| `the release tags here are not origin's` | run the workflow again on the newest commit; another run released meanwhile |
| `Resource not accessible by integration` | give the job `contents: write` |
| `… and a newer commit changed .github/workflows` | nothing, unless the newer commit's run is refused too; it releases these commits as well |
| `Reference already exists` | run the workflow again, which fetches the new tag |
| `v1.5.0 is a draft or a prerelease on GitHub` | publish it as a full release |

## A release that stopped halfway

Cadence makes the tag first, then the release. If the second part fails, the tag stays.

| Message | Do this |
| --- | --- |
| any failure after the tag was made | run the workflow again on that commit; it makes the missing release |
| `v1.5.0 has a tag and no release, so its own workflow run has to finish first` | run the workflow of v1.5.0's commit again, then this one |
| `v1.5.0 has a tag and no release, and its commits give v1.6.0` | the tag has another number than the commits give, such as one made by hand; make its release by hand |

Never delete or move a tag that was pushed. A package mirror may hold that version already.

## A Go project goes to v2

Go installs version 2 and later only when the module path ends in that number. Change `go.mod`, and every import of it:

```
module github.com/you/project/v2
```

A project without a `go.mod` at the top is never refused for this.
