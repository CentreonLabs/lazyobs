package app

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestCopyWritesTheSystemClipboardAndTheTerminal(t *testing.T) {
	defer clipboardWriter.Store(clipboardWriter.Load())
	for _, tc := range []struct {
		err   error
		level Level
		want  string
	}{
		{nil, LevelInfo, "log copied to the clipboard"},
		{errors.New("no xclip"), LevelWarn, "log sent to the terminal clipboard only (OSC 52): no xclip"},
	} {
		var got string
		clipboardWriter.Store(func(s string) error { got = s; return tc.err })
		batch, ok := Copy(`{"a":1}`, "log")().(tea.BatchMsg)
		if !ok || len(batch) != 2 {
			t.Fatalf("Copy should batch OSC 52 and the system clipboard")
		}
		var notice NotifyMsg
		for _, cmd := range batch {
			if n, ok := cmd().(NotifyMsg); ok {
				notice = n
			}
		}
		if got != `{"a":1}` || notice.Level != tc.level || !strings.Contains(notice.Text, tc.want) {
			t.Errorf("wrote %q, notice %+v", got, notice)
		}
	}
}
