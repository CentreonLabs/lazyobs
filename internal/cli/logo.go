package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// logoGlyphs is the Centreon logo over two cells, drawn by the Centreon
// Symbols Color font (assets/fonts, installed by install.sh on macOS).
const logoGlyphs = ""

const (
	logoFontFile = "CentreonSymbolsColor.ttf"
	envLogoFont  = "LAZYOBS_LOGO_FONT"
)

// logoFont reports whether the terminal can draw the logo. A program cannot
// tell whether a glyph was drawn, so it guesses: the font must be installed
// on this Mac, and the terminal must be here too (not over SSH).
// LAZYOBS_LOGO_FONT=1 or 0, then the logo-font setting (on, off), override
// the guess.
func logoFont(getenv func(string) string, setting, goos string, exists func(string) bool) bool {
	for _, v := range []string{getenv(envLogoFont), setting} {
		switch strings.ToLower(v) {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
	}
	if goos != "darwin" || getenv("SSH_CONNECTION") != "" || getenv("SSH_TTY") != "" {
		return false
	}
	dirs := []string{"/Library/Fonts"}
	if home := getenv("HOME"); home != "" {
		dirs = append(dirs, filepath.Join(home, "Library", "Fonts"))
	}
	for _, d := range dirs {
		if exists(filepath.Join(d, logoFontFile)) {
			return true
		}
	}
	return false
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// hostLogoFont applies logoFont to this machine.
func hostLogoFont(getenv func(string) string, setting string) bool {
	return logoFont(getenv, setting, runtime.GOOS, fileExists)
}
