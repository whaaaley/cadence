//go:build unix

package cli

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func git(t testing.TB, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t testing.TB, name, text string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

// project enters a new repository of one commit, with a gh that logs each call, fails those whose words FAIL matches, and runs AFTER once it has made a tag.
func project(t testing.TB) (log string) {
	t.Helper()
	bin := t.TempDir()
	log = filepath.Join(bin, "log")
	write(t, filepath.Join(bin, "gh"), "#!/bin/sh\necho \"$*\" >>\""+log+"\"\nif [ \"$2\" = view ]; then echo \"${STATE:-false}\"; fi\nif [ \"$2\" = create ]; then cat >>\""+log+"\"; fi\nif [ -n \"$FAIL\" ] && echo \"$*\" | grep -q \"$FAIL\"; then echo \"${SAYS:-refused}\" >&2; exit 1; fi\nif [ -n \"$AFTER\" ] && echo \"$*\" | grep -q git/refs; then sh -c \"$AFTER\"; fi\n")
	t.Setenv("PATH", bin+string(filepath.ListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAIL", "")
	t.Setenv("SAYS", "")
	t.Setenv("STATE", "")
	t.Setenv("AFTER", "")
	for key, value := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com"} {
		t.Setenv(key, value)
	}
	t.Chdir(t.TempDir())
	git(t, "init", "-q", "-b", "main")
	add(t, "chore: start")
	origin := filepath.Join(bin, "origin")
	git(t, "init", "-q", "--bare", origin)
	git(t, "remote", "add", "origin", origin)
	return log
}

func push(t testing.TB) {
	t.Helper()
	git(t, "push", "-q", "--tags", "origin", "HEAD:refs/heads/main")
}

func add(t testing.TB, messages ...string) {
	t.Helper()
	for _, message := range messages {
		git(t, "commit", "-q", "--allow-empty", "--cleanup=verbatim", "-m", message)
	}
}

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func cadence(t testing.TB, code int, args ...string) (string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if got := Run(args, env(map[string]string{"GITHUB_ACTIONS": "true", "GITHUB_SHA": git(t, "rev-parse", "HEAD"), "GITHUB_REF": "refs/heads/main"}), &stdout, &stderr); got != code {
		t.Fatalf("%q: exit %d, not %d: %s", args, got, code, stderr.String())
	}
	return stdout.String(), stderr.String()
}

func refuses(t testing.TB, want string, args ...string) {
	t.Helper()
	if stdout, stderr := cadence(t, 2, args...); stdout != "" || !strings.HasPrefix(stderr, "cadence: "+want) || !strings.Contains(stderr, "\nnext: ") {
		t.Fatalf("%q: stdout %q, stderr %q; want %q", args, stdout, stderr, want)
	}
}

func calls(t testing.TB, log string) string {
	t.Helper()
	text, err := os.ReadFile(log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(text)
}

func TestNextNumbersFromTheCommits(t *testing.T) {
	for _, c := range []struct {
		tags    []string
		commits []string
		want    string
	}{
		{nil, []string{"feat!: a"}, "v0.1.0"},
		{[]string{"v1.0.0-rc.1", "nightly", "v1"}, []string{"fix: a"}, "v0.1.0"},
		{[]string{"v0.2.9", "v0.2.10"}, []string{"fix: a", "docs: b"}, "v0.2.11"},
		{[]string{"v0.2.6"}, []string{"fix: a", "Feat(cli): b", "chore: c"}, "v0.3.0"},
		{[]string{"v0.2.6"}, []string{"feat: a", "fix: b\n\nwhy\n\nBREAKING CHANGE: c", "fix: d"}, "v0.3.0"},
		{[]string{"v1.4.2"}, []string{"Merge branch 'a'", "said feat: a"}, "v1.4.3"},
		{[]string{"v1.4.2"}, []string{"fix: a", "feat: b"}, "v1.5.0"},
		{[]string{"v1.4.2"}, []string{"fix: a\n\nBREAKING CHANGE: b", "feat: c"}, "v2.0.0"},
	} {
		project(t)
		for _, tag := range c.tags {
			git(t, "tag", tag)
		}
		add(t, c.commits...)
		if got, _ := cadence(t, 0, "next"); got != c.want+"\n" {
			t.Errorf("after %q, %q: got %q, want %s", c.tags, c.commits, got, c.want)
		}
	}
}

func TestNextWarnsInACloneWithoutItsTags(t *testing.T) {
	project(t)
	git(t, "tag", "v0.2.6")
	push(t)
	origin := git(t, "remote", "get-url", "origin")
	t.Chdir(t.TempDir())
	git(t, "clone", "-q", "-b", "main", origin, ".")
	git(t, "tag", "-d", "v0.2.6")
	const warning = "cadence: no release tag here, so this is the first release. If it isn't, run git fetch --tags\n"
	if stdout, stderr := cadence(t, 0, "next"); stdout != "v0.1.0\n" || stderr != warning {
		t.Errorf("without its tags: stdout %q, stderr %q", stdout, stderr)
	}
	if stdout, stderr := cadence(t, 0, "next", "--stable"); stdout != "v1.0.0\n" || stderr != warning {
		t.Errorf("with --stable: stdout %q, stderr %q", stdout, stderr)
	}
	git(t, "fetch", "-q", "--tags")
	if stdout, stderr := cadence(t, 0, "next"); stdout != "v0.2.6\n" || stderr != "" {
		t.Errorf("with its tags: stdout %q, stderr %q", stdout, stderr)
	}
}

func TestNextIsQuietWhereNoTagCanBeMissing(t *testing.T) {
	project(t)
	git(t, "remote", "remove", "origin")
	if stdout, stderr := cadence(t, 0, "next"); stdout != "v0.1.0\n" || stderr != "" {
		t.Errorf("next without a remote: stdout %q, stderr %q", stdout, stderr)
	}
	project(t)
	git(t, "config", "remote.origin.mirror", "invalid")
	if stdout, stderr := cadence(t, 0, "next"); stdout != "v0.1.0\n" || stderr != "" {
		t.Errorf("next where git can't list the remotes: stdout %q, stderr %q", stdout, stderr)
	}
	log := project(t)
	push(t)
	if stdout, stderr := cadence(t, 0, "release"); stdout != "v0.1.0\n" || stderr != "" {
		t.Errorf("release, whose tags are compared with origin's: stdout %q, stderr %q, calls %s", stdout, stderr, calls(t, log))
	}
}

func TestNextCountsFromAReleaseThatWasMergedIn(t *testing.T) {
	project(t)
	main := git(t, "branch", "--show-current")
	git(t, "checkout", "-q", "-b", "side")
	add(t, "feat!: released on its branch")
	git(t, "tag", "v0.2.0")
	git(t, "checkout", "-q", main)
	add(t, "fix: beside it")
	git(t, "merge", "-q", "--no-ff", "-m", "Merge branch 'side'", "side")
	if got, _ := cadence(t, 0, "next"); got != "v0.2.1\n" {
		t.Fatalf("got %q", got)
	}
}

func TestStableMakesTheFirstMajorRelease(t *testing.T) {
	project(t)
	if got, _ := cadence(t, 0, "next", "--stable"); got != "v1.0.0\n" {
		t.Fatalf("with no release: %q", got)
	}
	git(t, "tag", "v1.0.0")
	add(t, "fix: a")
	if got, _ := cadence(t, 0, "next", "--stable"); got != "v1.0.1\n" {
		t.Fatalf("after v1.0.0: %q", got)
	}
}

func TestNextRefuses(t *testing.T) {
	project(t)
	git(t, "tag", "v1.4.2")
	add(t, "feat!: a")
	if got, _ := cadence(t, 0, "next"); got != "v2.0.0\n" {
		t.Fatalf("a project with no go.mod: %q", got)
	}
	write(t, "go.mod", "module example.com/x\n")
	git(t, "add", "go.mod")
	add(t, "build: start a module")
	if err := os.Mkdir("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir("sub")
	refuses(t, "v2.0.0 needs the module path in go.mod, and every import of it, to end in /v2", "next")
	git(t, "tag", "v2.0.0")
	refuses(t, "v2.0.0 needs the module path in go.mod", "next")
	refuses(t, "v2.0.0 needs the module path in go.mod", "release")
	git(t, "tag", "-d", "v2.0.0")
	t.Chdir("..")
	write(t, "go.mod", "module example.com/x/v2 // moved\n")
	refuses(t, "v2.0.0 needs the module path in go.mod", "next")
	git(t, "add", "go.mod")
	add(t, "build: move the module")
	if got, _ := cadence(t, 0, "next"); got != "v2.0.0\n" {
		t.Fatalf("a moved module: %q", got)
	}
	from, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, "clone", "-q", "--depth", "1", "file://"+from, clone)
	t.Chdir(clone)
	refuses(t, "this clone is shallow, so it may lack the newest release: set fetch-depth: 0 for actions/checkout, or run git fetch --unshallow\n", "next")
	t.Chdir(from)
	git(t, "tag", "v1.5.0")
	git(t, "checkout", "-q", "HEAD^")
	add(t, "fix: elsewhere")
	refuses(t, "v1.5.0, the newest release, is not in this commit's history", "next")
	git(t, "tag", "v1.5.1000000000")
	refuses(t, "v1.5.1000000000 has a number too large to count on from", "next")
	git(t, "tag", "-d", "v1.5.1000000000", "v1.5.0")
	git(t, "tag", "v1.4.999999999", "HEAD^")
	refuses(t, "v1.4.1000000000 has a number too large to count on from", "next")
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"next"}, env(nil), &stdout, &stderr); code != 2 || !strings.HasPrefix(stderr.String(), "cadence: git rev-parse: ") {
		t.Fatalf("outside a repository: exit %d, %q", code, stderr.String())
	}
	git(t, "init", "-q")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"next"}, env(nil), &stdout, &stderr); code != 2 || !strings.HasPrefix(stderr.String(), "cadence: git rev-parse: ") || !strings.Contains(stderr.String(), "\nnext: ") {
		t.Fatalf("a repository with no commit: exit %d, %q", code, stderr.String())
	}
}

func TestReleaseRefusesWhenGitHubCannotSayWhatItCountsFrom(t *testing.T) {
	project(t)
	git(t, "tag", "v0.1.0")
	add(t, "fix: a")
	push(t)
	t.Setenv("FAIL", "release view v0.1.0")
	refuses(t, "gh release: exit status 1: refused", "release")
}

func TestReleaseTagsThenPublishes(t *testing.T) {
	log := project(t)
	git(t, "tag", "-a", "-m", "annotated", "v0.2.6")
	push(t)
	add(t, "fix: a", "feat: b")
	head, short := git(t, "rev-parse", "HEAD"), strings.Fields(git(t, "log", "--format=%h", "-2"))
	git(t, "config", "i18n.logOutputEncoding", "UTF-16LE")
	if got, _ := cadence(t, 0, "release"); got != "v0.3.0\n" {
		t.Fatalf("printed %q", got)
	}
	want := "release view v0.2.6 --json isDraft,isPrerelease --jq .isDraft or .isPrerelease\n" +
		"api repos/{owner}/{repo}/git/refs -f ref=refs/tags/v0.3.0 -f sha=" + head + "\n" +
		"release create v0.3.0 --verify-tag --title Release v0.3.0 --notes-file -\n" + short[0] + " feat: b\n" + short[1] + " fix: a"
	if got := calls(t, log); got != want {
		t.Fatalf("gh was called with\n%s\nwant\n%s", got, want)
	}
}

// GitHub lets a workflow's token tag only a commit whose workflow files are those of the main branch.
// It says the same to a token that may write nothing, so its own words stay.
func TestReleaseSaysWhenANewerCommitChangedAWorkflow(t *testing.T) {
	const forbidden = "gh: Resource not accessible by integration (HTTP 403)"
	for _, test := range []struct {
		name, file, says string
		behind, newer    bool
		elsewhere        bool // origin opens on develop, which alone holds the change
	}{
		{name: "a newer commit changed a workflow", file: ".github/workflows/check.yaml", says: forbidden, behind: true, newer: true},
		{name: "a newer commit changed something else", file: "README.md", says: forbidden, behind: true},
		{name: "this commit is the newest", file: ".github/workflows/check.yaml", says: forbidden},
		{name: "GitHub gives another reason", file: ".github/workflows/check.yaml", says: "gh: Reference already exists (HTTP 422)", behind: true},
		{name: "GitHub has had too many requests", file: ".github/workflows/check.yaml", says: "gh: API rate limit exceeded (HTTP 403)", behind: true},
		{name: "only another branch has the change", file: ".github/workflows/check.yaml", says: forbidden, behind: true, elsewhere: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			project(t)
			if err := os.MkdirAll(filepath.Dir(test.file), 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, test.file, "changed\n")
			git(t, "add", test.file)
			git(t, "commit", "-q", "-m", "ci: change a file")
			if test.elsewhere {
				git(t, "push", "-q", "origin", "HEAD:refs/heads/develop", "HEAD~1:refs/heads/main")
				git(t, "-C", git(t, "remote", "get-url", "origin"), "symbolic-ref", "HEAD", "refs/heads/develop")
			} else {
				push(t)
			}
			if test.behind {
				git(t, "checkout", "-q", "HEAD~1")
			}
			t.Setenv("FAIL", "git/refs")
			t.Setenv("SAYS", test.says)
			_, stderr := cadence(t, 2, "release")
			want := test.says + "\nnext: run the workflow again, which finishes a release that stopped halfway\n"
			if test.newer {
				want = test.says + ", and a newer commit changed .github/workflows\nnext: let the newer commit's run release these commits too, and if GitHub refuses that one, give the job contents: write\n"
			}
			if !strings.HasSuffix(stderr, want) {
				t.Errorf("said %q, not %q", stderr, want)
			}
		})
	}
}

func TestReleaseNeverReusesAVersion(t *testing.T) {
	log := project(t)
	t.Setenv("FAIL", "git/refs")
	refuses(t, "gh api: exit status 1: refused", "release")
	if strings.Contains(calls(t, log), "release create") {
		t.Fatal("a taken tag was released")
	}
	head := git(t, "rev-parse", "HEAD")
	for _, c := range []struct{ actions, sha, want string }{
		{"", head, "release runs only in GitHub Actions"},
		{"true", "", "GITHUB_SHA is "},
		{"true", strings.Repeat("a", 40), "GITHUB_SHA is "},
	} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"release"}, env(map[string]string{"GITHUB_ACTIONS": c.actions, "GITHUB_SHA": c.sha, "GH_TOKEN": "t"}), &stdout, &stderr)
		if code != 2 || stdout.Len() > 0 || !strings.HasPrefix(stderr.String(), "cadence: "+c.want) {
			t.Fatalf("%+v: exit %d, %q", c, code, stderr.String())
		}
	}
	if got := calls(t, log); strings.Count(got, "\n") != 1 {
		t.Fatalf("another commit reached GitHub:\n%s", got)
	}
}

func TestReleaseAgainFinishesOrDoesNothing(t *testing.T) {
	log := project(t)
	git(t, "tag", "v0.1.0")
	add(t, "fix: a")
	git(t, "tag", "v0.1.1")
	push(t)
	if got, _ := cadence(t, 0, "release"); got != "v0.1.1\n" || calls(t, log) != "release view v0.1.1 --json isDraft,isPrerelease --jq .isDraft or .isPrerelease\n" {
		t.Fatalf("a released commit: printed %q, called\n%s", got, calls(t, log))
	}
	t.Setenv("STATE", "true")
	refuses(t, "v0.1.1 is a draft or a prerelease on GitHub", "release")
	t.Setenv("FAIL", "release view")
	refuses(t, "gh release: exit status 1: refused", "release")
	t.Setenv("SAYS", "release not found")
	refuses(t, "v0.1.0 has a tag and no release, so its own workflow run has to finish first", "release")
	t.Setenv("STATE", "")
	t.Setenv("FAIL", "release view v0.1.1")
	if got, _ := cadence(t, 0, "release"); got != "v0.1.1\n" {
		t.Fatalf("a tag with no release: printed %q", got)
	}
	if got := calls(t, log); strings.Contains(got, "git/refs") || !strings.Contains(got, "release create v0.1.1 ") || !strings.HasSuffix(got, " fix: a") {
		t.Fatalf("a tag with no release: called\n%s", got)
	}
	add(t, "fix: b")
	refuses(t, "v0.1.1 has a tag and no release, so its own workflow run has to finish first", "release")
	git(t, "tag", "v0.3.0")
	push(t)
	t.Setenv("FAIL", "release view v0.3.0")
	refuses(t, "v0.3.0 has a tag and no release, and its commits give v0.1.2", "release")
	git(t, "tag", "v0.3.1", "HEAD^")
	refuses(t, "v0.3.0 already is a release of this commit, and v0.3.1 is newer", "next")
	git(t, "tag", "v0.3.2")
	refuses(t, "v0.3.0 already is a release of this commit, and v0.3.2 is newer", "next")
	push(t)
	t.Setenv("FAIL", "release view v0.3.2")
	refuses(t, "v0.3.0 already is a release of this commit", "release")
}

func TestReleaseAsksOriginForItsNewestRelease(t *testing.T) {
	log := project(t)
	git(t, "tag", "v0.1.0")
	add(t, "fix: a")
	push(t)
	git(t, "push", "-q", "origin", "HEAD:refs/tags/v0.2.0")
	refuses(t, "the release tags here are not origin's, whose newest is v0.2.0 at ", "release")
	git(t, "tag", "v0.2.0", "HEAD^")
	refuses(t, "the release tags here are not origin's, whose newest is v0.2.0 at ", "release")
	git(t, "tag", "-f", "v0.2.0", "HEAD")
	git(t, "push", "-q", "-f", "origin", "HEAD^:refs/tags/v0.2.0")
	refuses(t, "the release tags here are not origin's, whose newest is v0.2.0 at ", "release")
	git(t, "push", "-q", "-f", "origin", "HEAD:refs/tags/v0.2.0", "HEAD:refs/tags/v0.2.1")
	refuses(t, "the release tags here are not origin's, whose newest is v0.2.1 at ", "release")
	git(t, "push", "-q", "--delete", "origin", "v0.2.1", "v0.1.0")
	refuses(t, "the release tags here are not origin's, whose newest is v0.2.0 at ", "release")
	git(t, "remote", "remove", "origin")
	refuses(t, "git ls-remote: ", "release")
	if got := calls(t, log); got != "" {
		t.Fatalf("gh was called:\n%s", got)
	}
}

func TestUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"help"}, env(nil), &stdout, &stderr); code != 0 || stdout.String() != page {
		t.Fatalf("help: exit %d", code)
	}
	for _, flag := range []string{"--version", "-v"} {
		stdout.Reset()
		if code := Run([]string{flag}, env(nil), &stdout, &stderr); code != 0 || stdout.String() != "cadence (devel)\n" {
			t.Errorf("%s: exit %d, %q", flag, code, stdout.String())
		}
	}
	for _, args := range [][]string{nil, {"publish"}, {"next", "--bogus"}, {"--stable"}, {"next", "--stable", "x"}} {
		stderr.Reset()
		if code := Run(slices.Clone(args), env(nil), &stdout, &stderr); code != 2 || !strings.HasPrefix(stderr.String(), "cadence: usage: ") {
			t.Errorf("%q: exit %d, %q", args, code, stderr.String())
		}
	}
}

// BenchmarkNext times cadence next on 200 commits since the newest release, its real task in every release run.
func BenchmarkNext(b *testing.B) {
	project(b)
	git(b, "tag", "v1.0.0")
	for i := range 200 {
		add(b, []string{"fix: mend it", "feat: add it", "docs: say it"}[i%3])
	}
	b.ReportAllocs()
	for b.Loop() {
		if Run([]string{"next"}, env(nil), io.Discard, io.Discard) != 0 {
			b.Fatal("cadence next failed")
		}
	}
}

func TestReleaseKeepsTheTagWhenItsNotesFail(t *testing.T) {
	log := project(t)
	git(t, "tag", "v0.1.0")
	add(t, "fix: a")
	push(t)
	t.Setenv("AFTER", "rm -rf .git/objects/??")

	stdout, stderr := cadence(t, 2, "release")

	got := calls(t, log)
	if stdout != "" || !strings.HasPrefix(stderr, "cadence: git log: ") || !strings.Contains(stderr, "\nnext: run the workflow again, which finishes a release that stopped halfway\n") || !strings.Contains(got, "git/refs -f ref=refs/tags/v0.1.1 ") || strings.Contains(got, "release create") {
		t.Fatalf("stdout %q, stderr %q, gh called\n%s", stdout, stderr, got)
	}
}
