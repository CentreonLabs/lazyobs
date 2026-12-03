package cli

import "testing"

func TestChooseSplash(t *testing.T) {
	for _, tc := range []struct {
		setting, last, want string
		ok, err             bool
	}{
		{"", "", "invaders", true, false},
		{"rotate", "invaders", "logo", true, false},
		{"", "logo", "matrix", true, false},
		{"", "matrix", "invaders", true, false},      // back to the first
		{"", "removed-one", "invaders", true, false}, // unknown last: the first
		{"matrix", "matrix", "matrix", true, false},  // fixed
		{"off", "logo", "", false, false},
		{"fireworks", "", "", false, true},
	} {
		anim, ok, err := chooseSplash(tc.setting, tc.last)
		if anim.Name != tc.want || ok != tc.ok || (err != nil) != tc.err {
			t.Errorf("%q after %q: %q %v %v", tc.setting, tc.last, anim.Name, ok, err)
		}
	}
}
