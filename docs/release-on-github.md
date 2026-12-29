# Release from GitHub Actions

[Start here](start.md)

## Add the job

Put this beside the job that runs your checks, here named `check`:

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

Each push to `main` that passes its checks is now a release. Your project can be in any language: Go is there to run cadence.

What to keep, and why:

| Line | Without it |
| --- | --- |
| `if:`, with your main branch | a run started by hand on another branch can release it, and main is refused until it holds that commit |
| `cancel-in-progress: false` | a run can be cut short, and leave a tag with no release |
| `contents: write` and `GH_TOKEN` | GitHub refuses the tag |
| `fetch-depth: 0` | cadence refuses, since it can't see the older releases |

When pushes come fast, GitHub may skip a waiting run. The next release then holds those commits too.

## Go to v1.0.0

Before v1.0.0, a breaking change raises only the middle number. Once your users can rely on the project, add `--stable`:

```yaml
      run: go run github.com/whaaaley/cadence@v0.2.36 release --stable
```

The next release is v1.0.0, also when it is the first. After that the flag changes nothing, so it can stay.

## Add files to the release

`cadence release` prints the version, so a later step can use it:

```yaml
    - env:
        GH_TOKEN: ${{ github.token }}
      run: |
        tag=$(go run github.com/whaaaley/cadence@v0.2.36 release)
        gh release upload "$tag" dist/app.tar.gz
```

A second run on the same commit prints the same version. So let the step skip files the release already has, and replace one whose upload never finished.
