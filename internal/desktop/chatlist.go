package desktop

import (
	"fmt"
	"slices"
	"time"

	"github.com/nadimtuhin/wa/internal/whatsapp"
)

const (
	maxPages   = 40
	scrollTime = 300 * time.Millisecond
)

type listRow struct {
	label          string
	isCommunityRow bool
	row, button    element
}

// chatList is WhatsApp's sidebar, or a fake one in tests.
type chatList interface {
	textOnScreen() (string, error)
	rows() ([]listRow, error)
	scroll(isDown bool) error
	open(row listRow) error
}

// openFromList opens a chat by pressing its row. It never types into WhatsApp's search: in the
// background WhatsApp can hold keystrokes back and put them in another chat's message box later.
// The caller must check which chat opened.
func openFromList(list chatList, chat whatsapp.Chat, settle time.Duration) error {
	for _, isDown := range []bool{false, true} {
		isOpened, err := openWhileScrolling(list, chat, isDown, settle)
		if isOpened || err != nil {
			return err
		}
	}
	return fmt.Errorf("%q is not in WhatsApp's chat list. If it is archived, or the list is filtered, show it there and try again", chat.Name)
}

func openWhileScrolling(list chatList, chat whatsapp.Chat, isDown bool, settle time.Duration) (isOpened bool, err error) {
	var previous []string
	for range maxPages {
		rows, err := list.rows()
		if err != nil {
			return false, err
		}
		var labels []string
		var matching []listRow
		for _, row := range rows {
			labels = append(labels, row.label)
			if whatsapp.ListRowMatches(row.label, row.isCommunityRow, chat) {
				matching = append(matching, row)
			}
		}
		if len(matching) > 1 {
			return false, fmt.Errorf("WhatsApp's chat list shows more than one chat called %q", chat.Name)
		}
		if len(matching) == 1 {
			return true, openUnlessDraft(list, matching[0])
		}
		if slices.Equal(labels, previous) {
			return false, nil
		}
		previous = labels
		if err := list.scroll(isDown); err != nil {
			return false, err
		}
		time.Sleep(settle)
	}
	return false, nil
}

// openUnlessDraft looks again because the user may have started writing since the first check.
func openUnlessDraft(list chatList, row listRow) error {
	text, err := list.textOnScreen()
	if err != nil {
		return err
	}
	if text != "" {
		return errDraft
	}
	return list.open(row)
}
