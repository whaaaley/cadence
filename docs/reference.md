# cadence reference

[Back to the README](../README.md)

Every case in which cadence refuses.

## Exit codes and refusals

Cadence exits 2 and says why when:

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

Each case but the last comes before cadence creates anything.
`cadence release` pushes the tag first, so when writing the notes or creating the release fails after that, the tag stays.
Running the workflow again on that commit finds the tag with no release and, as long as its commits give the same version, creates the release.
