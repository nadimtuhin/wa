package desktop

import (
	"errors"
	"strings"
	"testing"

	"github.com/nadimtuhin/wa/internal/whatsapp"
)

// fakeChatList shows one page of names at a time.
type fakeChatList struct {
	pages     [][]string
	page      int
	draft     string
	draftFail error
	readFail  error
	opened    string
}

func (f *fakeChatList) textOnScreen() (string, error) { return f.draft, f.draftFail }

func (f *fakeChatList) rows() ([]listRow, error) {
	var rows []listRow
	for _, name := range f.pages[f.page] {
		rows = append(rows, listRow{label: name, isCommunityRow: strings.Contains(name, ", ")})
	}
	return rows, f.readFail
}

func (f *fakeChatList) scroll(isDown bool) error {
	if isDown {
		f.page = min(f.page+1, len(f.pages)-1)
	} else {
		f.page = max(f.page-1, 0)
	}
	return nil
}

func (f *fakeChatList) open(row listRow) error { f.opened = row.label; return nil }

func TestOpenFromList(t *testing.T) {
	pages := [][]string{{"Mother", "Rahim"}, {"Office, Family"}, {"Karim", "Karim"}}
	cases := map[string]struct {
		name       string
		list       fakeChatList
		wantOpened string
		wantError  string
	}{
		"on screen":            {"Rahim", fakeChatList{pages: pages}, "Rahim", ""},
		"further down":         {"Family", fakeChatList{pages: pages}, "Office, Family", ""},
		"further up":           {"Mother", fakeChatList{pages: pages, page: 2}, "Mother", ""},
		"partial name":         {"Rah", fakeChatList{pages: pages}, "", "not in WhatsApp's chat list"},
		"same name twice":      {"Karim", fakeChatList{pages: pages}, "", "more than one"},
		"user is writing":      {"Rahim", fakeChatList{pages: pages, draft: "half"}, "", "draft"},
		"draft cannot be read": {"Rahim", fakeChatList{pages: pages, draftFail: errors.New("busy")}, "", "busy"},
		"list cannot be read":  {"Rahim", fakeChatList{pages: pages, readFail: errors.New("busy")}, "", "busy"},
	}
	for name, c := range cases {
		err := openFromList(&c.list, whatsapp.Chat{Name: c.name, IsGroup: true}, 0)

		if c.list.opened != c.wantOpened {
			t.Errorf("%s: opened %q, want %q", name, c.list.opened, c.wantOpened)
		}
		if (c.wantError == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.wantError)) {
			t.Errorf("%s: err = %v, want %q", name, err, c.wantError)
		}
	}
}
