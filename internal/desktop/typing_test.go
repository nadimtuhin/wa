package desktop

import (
	"errors"
	"testing"
	"time"
)

type fakeSearchBox struct {
	lostTries      int
	rewrittenTo    string
	draftAfterTry  int
	unreadable     error
	tries          int
	text           string
	failingToStart error
}

func (f *fakeSearchBox) textOnScreen() (string, error) {
	if f.draftAfterTry > 0 && f.tries >= f.draftAfterTry {
		return "half a message", nil
	}
	return "", f.unreadable
}

func (f *fakeSearchBox) startSearch() error {
	f.tries++
	f.text = ""
	return f.failingToStart
}

func (f *fakeSearchBox) typeSearch(text string) {
	if f.tries <= f.lostTries {
		return
	}
	f.text = text
	if f.rewrittenTo != "" {
		f.text = f.rewrittenTo
	}
}

func (f *fakeSearchBox) searchText() string { return f.text }

func TestEnterSearch(t *testing.T) {
	failure := errors.New("failure")
	cases := map[string]struct {
		box       fakeSearchBox
		wantTries int
		wantError bool
	}{
		"arrives at once":               {fakeSearchBox{}, 1, false},
		"letters lost twice":            {fakeSearchBox{lostTries: 2}, 3, false},
		"letters always lost":           {fakeSearchBox{lostTries: 9}, 3, true},
		"autocorrected":                 {fakeSearchBox{rewrittenTo: "the"}, 1, false},
		"search never opens":            {fakeSearchBox{failingToStart: failure}, 3, true},
		"draft started after first try": {fakeSearchBox{lostTries: 9, draftAfterTry: 1}, 1, true},
		"message box unreadable":        {fakeSearchBox{unreadable: failure}, 0, true},
	}
	for name, c := range cases {
		err := enterSearch(&c.box, "teh", 20*time.Millisecond)

		if c.box.tries != c.wantTries || (err != nil) != c.wantError {
			t.Errorf("%s: %d tries, err = %v", name, c.box.tries, err)
		}
	}
}

func TestADraftIsReportedAsADraft(t *testing.T) {
	box := &fakeSearchBox{lostTries: 9, draftAfterTry: 1}

	if err := enterSearch(box, "Rahim", 20*time.Millisecond); !errors.Is(err, errDraft) {
		t.Errorf("err = %v, want the draft error", err)
	}
}

func TestAChatWithADraftIsNotLeft(t *testing.T) {
	for _, hasDraft := range []bool{true, false} {
		box := &fakeSearchBox{tries: 1}
		if hasDraft {
			box.draftAfterTry = 1
		}
		hasLeft := false

		err := leaveChat(box, func() error { hasLeft = true; return nil })

		if hasLeft == hasDraft || errors.Is(err, errDraft) != hasDraft {
			t.Errorf("draft %v: left %v, err = %v", hasDraft, hasLeft, err)
		}
	}
}

func TestSearchTermStopsAtALineBreak(t *testing.T) {
	if got := searchTerm("Rahim\nUncle"); got != "Rahim" && got != "Uncle" {
		t.Errorf("searchTerm = %q", got)
	}
}
