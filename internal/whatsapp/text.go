package whatsapp

import (
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const minimumPhoneDigits = 8

// Clean removes the invisible direction marks WhatsApp wraps names in, which break comparisons.
func Clean(text string) string {
	withoutMarks := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, text)
	return strings.TrimSpace(withoutMarks)
}

// SameText compares ignoring how accents and vowel signs are encoded, which varies between apps.
func SameText(a, b string) bool {
	return norm.NFC.String(a) == norm.NFC.String(b)
}

func sameName(a, b string) bool {
	return strings.EqualFold(norm.NFC.String(Clean(a)), norm.NFC.String(Clean(b)))
}

// SafeForTerminal drops control characters: messages come from other people,
// so escape codes in them must not reach the terminal.
func SafeForTerminal(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, text)
}

// OneLine keeps a name with line breaks from posing as extra output lines.
func OneLine(name string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(name)
}

// phoneDigits returns the digits of a number such as "+880 1700-000001", or "" if text is not a number.
func phoneDigits(text string) string {
	for _, r := range text {
		if !strings.ContainsRune("0123456789+-() ", r) {
			return ""
		}
	}
	digits := onlyDigits(text)
	if len(digits) < minimumPhoneDigits {
		return ""
	}
	return digits
}

func onlyDigits(text string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, text)
}

const (
	typeContact = 4
	typeDeleted = 14
)

var mediaLabels = map[int]string{
	1: "image", 2: "video", 3: "audio", typeContact: "contact", 5: "location",
	8: "document", 11: "gif", 15: "sticker", 46: "poll", 59: "call",
}

func describeMessage(messageType int, text, caption, contactName string) string {
	// The text of a deleted message is only an internal ID.
	if messageType == typeDeleted {
		return "[deleted]"
	}
	label, isMedia := mediaLabels[messageType]
	if !isMedia {
		if text == "" {
			return fmt.Sprintf("[unsupported message type %d]", messageType)
		}
		return text
	}
	detail := caption
	if messageType == typeContact {
		detail = contactName
	} else if detail == "" {
		detail = text
	}
	if detail == "" {
		return "[" + label + "]"
	}
	return "[" + label + "] " + detail
}
