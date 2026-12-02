package semver

import "testing"

func TestVersionCompare(t *testing.T) {
	order := []string{
		"0.9.0", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2",
		"1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1", "1.1.0", "2.0.0", "10.0.0",
	}
	for i := range order {
		for j := range order {
			a, err1 := Parse(order[i])
			b, err2 := Parse(order[j])
			if err1 != nil || err2 != nil {
				t.Fatal(err1, err2)
			}
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := a.Compare(b); got != want {
				t.Errorf("%s vs %s = %d, want %d", order[i], order[j], got, want)
			}
		}
	}
}

func TestParse(t *testing.T) {
	for in, want := range map[string]string{"v1.2.3": "1.2.3", "1.2.3+build.5": "1.2.3", "v1.0.0-rc.1+x": "1.0.0-rc.1"} {
		v, err := Parse(in)
		if err != nil || v.String() != want {
			t.Errorf("%s -> %v %v", in, v, err)
		}
	}
	for _, bad := range []string{"", "dev", "1.2", "1.2.3.4", "01.2.3", "1.2.x", "1.2.3-", "1.2.3-a..b", "1.2.3-01", "1.2.3-a_b", "99999999999999999999.0.0", "v", "1.-1.0"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
