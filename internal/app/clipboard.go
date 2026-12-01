package app

import (
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
)

// clipboardWriter writes to the system clipboard (pbcopy, xclip/xsel/wl-copy,
// the Windows API). Tests replace it with DisableSystemClipboard.
var clipboardWriter atomic.Value // func(string) error

func init() { clipboardWriter.Store(clipboard.WriteAll) }

// DisableSystemClipboard stops Copy from touching the system clipboard, so
// that tests leave the developer's clipboard alone.
func DisableSystemClipboard() {
	clipboardWriter.Store(func(string) error { return nil })
}

// Copy puts text in the clipboard and reports it as what ("log", "trace ID").
// It writes the system clipboard and also sends the text to the terminal
// (OSC 52), which reaches the local clipboard over SSH in the terminals that
// support it; Apple's Terminal does not, hence both.
func Copy(text, what string) tea.Cmd {
	write := clipboardWriter.Load().(func(string) error) //nolint:forcetypeassert // only funcs are stored
	return tea.Batch(tea.SetClipboard(text), func() tea.Msg {
		if err := write(text); err != nil {
			return NotifyMsg{Level: LevelWarn, Text: what + " sent to the terminal clipboard only (OSC 52): " + err.Error()}
		}
		return NotifyMsg{Level: LevelInfo, Text: what + " copied to the clipboard"}
	})
}
