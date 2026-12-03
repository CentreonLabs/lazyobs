package cli

import "testing"

func TestLogoFont(t *testing.T) {
	installed := func(p string) bool { return p == "/Users/me/Library/Fonts/CentreonSymbolsColor.ttf" }
	none := func(string) bool { return false }
	for _, tc := range []struct {
		name    string
		env     map[string]string
		setting string
		goos    string
		exists  func(string) bool
		want    bool
	}{
		{"installed on this Mac", map[string]string{"HOME": "/Users/me"}, "", "darwin", installed, true},
		{"not installed", map[string]string{"HOME": "/Users/me"}, "", "darwin", none, false},
		{"over SSH the terminal is elsewhere", map[string]string{"HOME": "/Users/me", "SSH_CONNECTION": "1.2.3.4 22"}, "", "darwin", installed, false},
		{"not macOS", map[string]string{"HOME": "/Users/me"}, "", "linux", installed, false},
		{"forced on", map[string]string{envLogoFont: "1"}, "", "linux", none, true},
		{"forced off", map[string]string{"HOME": "/Users/me", envLogoFont: "off"}, "", "darwin", installed, false},
		{"system-wide font", map[string]string{}, "", "darwin", func(p string) bool { return p == "/Library/Fonts/CentreonSymbolsColor.ttf" }, true},
		{"setting on", map[string]string{}, "on", "linux", none, true},
		{"setting off", map[string]string{"HOME": "/Users/me"}, "off", "darwin", installed, false},
		{"env wins over the setting", map[string]string{envLogoFont: "0"}, "on", "darwin", installed, false},
	} {
		got := logoFont(func(k string) string { return tc.env[k] }, tc.setting, tc.goos, tc.exists)
		if got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
}
