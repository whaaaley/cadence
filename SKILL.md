---
name: cadence
description: "Numbers and publishes GitHub releases from Conventional Commits. Use when setting up a release workflow with cadence, when asking what version a push would release, when a release run refuses or stops halfway, or when taking a project to 1.0.0."
---

Run `cadence next` to see what version the checked out commit would release, and never pick or write down a number by hand
It reads every commit since the newest `vX.Y.Z` tag, so fetch tags first

Change the number by changing what the commits say, since the type of each one decides it: `!` for a breaking change, `feat` for something new, and any other type for a patch
Fix a wrong type before pushing, because a published version can't be taken back

Leave `cadence release` to GitHub Actions, where `GITHUB_SHA` names the commit the checks ran on
It refuses to run elsewhere, and setting `GITHUB_ACTIONS` by hand to get past that publishes a commit nothing has checked

Pin cadence's version in the workflow, as `go run github.com/whaaaley/cadence@<version> release`, and check out with `fetch-depth: 0`

Run the workflow again when a release stops halfway, since that finishes the release under the same version
Never delete or move a tag to free its number: a package mirror may hold it already

Read exit 0 as the version printed, and published by `release`, and exit 2 as a refusal
The `cadence:` line on `stderr` says why, and the `next:` line says what to do

Pass `--stable` only when the user asks for 1.0.0, since it promises that only a major release breaks anyone
