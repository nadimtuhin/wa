package whatsapp

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

const maxCandidatesShown = 10

// FindChat finds a chat by JID, exact name or phone number. A partial name only
// produces suggestions, so a typo cannot pick a recipient.
func FindChat(query string, chats []Chat) (Chat, error) {
	wanted := Clean(query)
	if wanted == "" {
		return Chat{}, errors.New("the chat name is empty")
	}
	for _, chat := range chats {
		if chat.JID == wanted {
			return chat, nil
		}
	}

	matches := filterChats(chats, func(chat Chat) bool { return sameName(chat.Name, wanted) })
	if phone := phoneDigits(wanted); phone != "" {
		matches = filterChats(chats, func(chat Chat) bool { return belongsToPhone(chat, phone, wanted) })
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return Chat{}, fmt.Errorf("several chats match %q. Use a JID:\n%s", query, candidateLines(matches))
	}

	suggestions := filterChats(chats, func(chat Chat) bool { return NameContains(chat, wanted) })
	if len(suggestions) == 0 {
		return Chat{}, fmt.Errorf("no chat called %q. Try: wa list <part of the name>", query)
	}
	return Chat{}, fmt.Errorf("no chat called exactly %q. Did you mean:\n%s", query, candidateLines(suggestions))
}

// belongsToPhone never accepts a group: anyone can name one after someone's phone number.
func belongsToPhone(chat Chat, phone, typed string) bool {
	if chat.Phone != "" {
		return chat.Phone == phone
	}
	return !chat.IsGroup && sameName(chat.Name, typed)
}

func NameContains(chat Chat, part string) bool {
	return strings.Contains(strings.ToLower(chat.Name), strings.ToLower(part))
}

func filterChats(chats []Chat, keep func(Chat) bool) []Chat {
	var kept []Chat
	for _, chat := range chats {
		if keep(chat) {
			kept = append(kept, chat)
		}
	}
	return kept
}

func candidateLines(chats []Chat) string {
	var lines []string
	for _, chat := range chats[:min(len(chats), maxCandidatesShown)] {
		lines = append(lines, fmt.Sprintf("  %s  %s", OneLine(chat.Name), chat.JID))
	}
	return strings.Join(lines, "\n")
}

// HeaderMatches reports whether the open chat's header belongs to chat.
func HeaderMatches(header string, chat Chat) bool {
	shown := Clean(header)
	if shown == "" {
		return false
	}
	if chat.IsSelf {
		return strings.HasSuffix(shown, "(You)")
	}
	if SameText(shown, chat.Name) {
		return true
	}
	// Accessibility spells numbers out for speech: "+ 8 8 0,1 7 0 0".
	digits := phoneDigits(chat.Name)
	return digits != "" && onlyDigits(shown) == digits && !strings.ContainsFunc(shown, unicode.IsLetter)
}

// ListRowMatches reports whether a row of the chat list is chat. A community group is shown as
// "Community, Group", which only counts for such rows: another chat may really be named that way.
func ListRowMatches(label string, isCommunityRow bool, chat Chat) bool {
	return HeaderMatches(label, chat) || isCommunityRow && strings.HasSuffix(Clean(label), ", "+chat.Name)
}
