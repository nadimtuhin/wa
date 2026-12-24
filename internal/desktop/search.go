package desktop

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nadimtuhin/wa/internal/whatsapp"
)

// openBySearch opens a chat from the sidebar search. The caller must check which chat opened.
func (app window) openBySearch(chat whatsapp.Chat) error {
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
	if !waitUntil(3*time.Second, func() bool { return app.seesNow(closeSearchButton) }) {
		return errors.New("WhatsApp's search did not open")
	}
	defer app.press(closeSearchButton)
	app.typeSearch(searchTerm(chat.Name))

	var results []searchResult
	isFound := waitUntil(5*time.Second, func() bool {
		results, err = app.matchingResults(chat)
		return err == nil && len(results) > 0
	})
	if !isFound {
		return errors.Join(fmt.Errorf("WhatsApp's search did not find %q", chat.Name), err)
	}
	if len(results) != 1 {
		return fmt.Errorf("WhatsApp's search shows %d chats called %q", len(results), chat.Name)
	}
	return results[0].button.press()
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
	parts := strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune(`'"-.`, r) })
	longest := ""
	for _, part := range parts {
		if part = strings.TrimSpace(part); len(part) > len(longest) {
			longest = part
		}
	}
	return longest
}
