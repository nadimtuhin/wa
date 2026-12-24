package desktop

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nadimtuhin/wa/internal/whatsapp"
)

const (
	searchLimit = 5 * time.Second
	steadyTime  = 600 * time.Millisecond
)

// openBySearch opens a chat from the sidebar search. The caller must check which chat opened.
func (app window) openBySearch(chat whatsapp.Chat) error {
	defer app.press(closeSearchButton)
	if err := enterSearch(app, searchTerm(chat.Name), typingLimit); err != nil {
		return err
	}

	look := func() ([]searchResult, error) { return app.matchingResults(chat) }
	result, err := waitForSingleResult(look, chat.Name, searchLimit, steadyTime)
	if err != nil {
		return err
	}
	return leaveChat(app, result.button.press)
}

// startSearch opens an empty search that is ready for typing.
func (app window) startSearch() error {
	isSearching, err := app.isShowing(closeSearchButton)
	if err != nil {
		return err
	}
	if isSearching {
		if err := app.press(closeSearchButton); err != nil {
			return err
		}
	}
	if err := app.press(searchField); err != nil {
		return err
	}
	if !waitUntil(3*time.Second, func() bool { return app.seesNow(closeSearchButton) && app.isSearchFocused() }) {
		return errors.New("WhatsApp's search did not open. Leave the WhatsApp window alone and try again")
	}
	return nil
}

// waitForSingleResult waits until the search shows exactly one match and keeps showing only that.
// While redrawing, WhatsApp can list the same chat twice for a moment. Two rows that differ are
// two chats, so those are refused even if one goes away.
func waitForSingleResult(look func() ([]searchResult, error), name string, limit, steadyFor time.Duration) (searchResult, error) {
	var results []searchResult
	var err error
	var singleSince time.Time
	sawDifferentChats := false
	isSteady := waitUntil(limit, func() bool {
		results, err = look()
		if err != nil || len(results) != 1 {
			singleSince = time.Time{}
			sawDifferentChats = sawDifferentChats || !areSameChat(results)
			return sawDifferentChats
		}
		if singleSince.IsZero() {
			singleSince = time.Now()
		}
		return time.Since(singleSince) >= steadyFor
	})
	switch {
	case sawDifferentChats || len(results) > 1:
		return searchResult{}, fmt.Errorf("WhatsApp's search shows more than one chat called %q", name)
	case isSteady:
		return results[0], nil
	case len(results) == 1:
		return searchResult{}, fmt.Errorf("WhatsApp's search for %q did not settle. Try again", name)
	default:
		return searchResult{}, errors.Join(fmt.Errorf("WhatsApp's search did not find %q", name), err)
	}
}

func areSameChat(results []searchResult) bool {
	for _, result := range results {
		if result.label != results[0].label || result.preview != results[0].preview {
			return false
		}
	}
	return true
}

func (app window) matchingResults(chat whatsapp.Chat) ([]searchResult, error) {
	results, err := app.chatSearchResults()
	if err != nil {
		return nil, err
	}
	var matching []searchResult
	for _, result := range results {
		if whatsapp.SearchResultMatches(result.label, chat) {
			matching = append(matching, result)
		}
	}
	return matching, nil
}

// searchTerm is the longest part of a name free of the quotes, dashes and dots that macOS
// rewrites while typing. Results are still matched against the full name.
func searchTerm(name string) string {
	parts := strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune("'\"-.\r\n", r) })
	longest := ""
	for _, part := range parts {
		if part = strings.TrimSpace(part); len(part) > len(longest) {
			longest = part
		}
	}
	return longest
}
