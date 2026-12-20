package version

import "testing"

func TestParse(t *testing.T) {
	for tag, want := range map[string]Version{"v0.0.0": {}, "v1.20.3": {1, 20, 3}, "v999999999.0.1": {999999999, 0, 1}} {
		if v, release, err := Parse(tag); v != want || !release || err != nil || v.String() != tag {
			t.Errorf("%s: got %v, %v, %v", tag, v, release, err)
		}
	}
	for _, tag := range []string{"", "1.2.3", "v1.2", "v01.2.3", "v1.2.3-rc.1", "v1.2.3+b", "xv1.2.3"} {
		if _, release, err := Parse(tag); release || err != nil {
			t.Errorf("%s: release %v, %v", tag, release, err)
		}
	}
	if _, release, err := Parse("v0.2.1000000000"); !release || err == nil || err.Error() != "v0.2.1000000000 has a number too large to count on from" {
		t.Errorf("ten digits: release %v, %v", release, err)
	}
}

func TestNext(t *testing.T) {
	for _, c := range []struct {
		from, want Version
		bump       Bump
	}{
		{Version{0, 2, 6}, Version{0, 2, 7}, Patch},
		{Version{0, 2, 6}, Version{0, 3, 0}, Minor},
		{Version{0, 2, 6}, Version{0, 3, 0}, Major},
		{Version{1, 4, 2}, Version{1, 4, 3}, Patch},
		{Version{1, 4, 2}, Version{1, 5, 0}, Minor},
		{Version{1, 4, 2}, Version{2, 0, 0}, Major},
	} {
		if got := c.from.Next(c.bump); got != c.want {
			t.Errorf("%s by %d: got %s, want %s", c.from, c.bump, got, c.want)
		}
	}
}

func TestCompareReadsNumbers(t *testing.T) {
	ordered := []Version{{0, 2, 9}, {0, 2, 10}, {0, 10, 0}, {1, 0, 0}}
	for i, a := range ordered {
		for j, b := range ordered {
			if got := Compare(a, b); got < 0 != (i < j) || got > 0 != (i > j) {
				t.Errorf("%s against %s: %d", a, b, got)
			}
		}
	}
}
