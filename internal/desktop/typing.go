package desktop

import (
	"errors"
	"strings"
	"time"

	"github.com/nadimtuhin/wa/internal/whatsapp"
)

const (
	searchAttempts = 3
	typingLimit    = 3 * time.Second
)

// searchBox is WhatsApp's sidebar search, or a fake one in tests.
type searchBox interface {
	textOnScreen() (string, error)
	startSearch() error
	typeSearch(text string)
	searchText() string
}

// enterSearch types a search and tries again when nothing arrived: letters typed while the user
// switches windows can get lost. Changed text, such as an autocorrected word, is fine, because
// results are matched against the full name anyway.
func enterSearch(box searchBox, term string, limit time.Duration) error {
	var err error
	for range searchAttempts {
		// The user may have started writing since the last look, and leaving the chat could lose that.
		if err := refuseIfDraft(box); err != nil {
			return err
		}
		if err = box.startSearch(); err != nil {
			continue
		}
		box.typeSearch(term)
		waitUntil(limit, func() bool { return whatsapp.SameText(strings.ToLower(box.searchText()), strings.ToLower(term)) })
		if box.searchText() != "" {
			return nil
		}
		err = errors.New("WhatsApp's search box did not take the name. Leave the WhatsApp window alone and try again")
	}
	return err
}

// leaveChat runs open, which switches chats, unless that would leave a draft behind.
func leaveChat(box searchBox, open func() error) error {
	if err := refuseIfDraft(box); err != nil {
		return err
	}
	return open()
}

func refuseIfDraft(box searchBox) error {
	text, err := box.textOnScreen()
	if err != nil {
		return err
	}
	if text != "" {
		return errDraft
	}
	return nil
}
