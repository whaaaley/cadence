# Start here

Cadence picks a project's next version number from its commits, and releases it on GitHub.

## 1. See the next version

Try it in an empty folder:

```sh
git init
git commit --allow-empty -m "feat: say hello"
cadence next
```

```
v0.1.0
```

A project's first release is `v0.1.0`, unless you [start at v1.0.0](release-on-github.md#go-to-v100). Mark it as released, and add a fix:

```sh
git tag v0.1.0
git commit --allow-empty -m "fix: say it louder"
cadence next
```

```
v0.1.1
```

`cadence next` only prints. It changes nothing.

## 2. Know what decides the number

The kind of change, as your [Conventional Commits](https://www.conventionalcommits.org/) say it:

| Since the last release | From v0.4.2 | From v1.4.2 |
| --- | --- | --- |
| a breaking change, such as `feat!: drop a flag` | v0.5.0 | v2.0.0 |
| something new, such as `feat: add a flag` | v0.5.0 | v1.5.0 |
| anything else | v0.4.3 | v1.4.3 |

The biggest change decides, however many commits there are. So fix a wrong type before you push.

## 3. Release on every push

GitHub Actions runs `cadence release`, which makes the tag and the release. [Release from GitHub Actions](release-on-github.md) has the job to copy.

## What next

| I want to | Read |
| --- | --- |
| release each push to main, or go to v1.0.0 | [Release from GitHub Actions](release-on-github.md) |
| know why cadence stopped | [Fix a refused release](fix-a-refused-release.md) |
| look something up | [Reference](reference.md) |
