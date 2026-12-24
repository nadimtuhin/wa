// Package whatsapp reads the data the WhatsApp desktop app keeps on this Mac.
package whatsapp

import (
	"strings"
	"time"
)

type Chat struct {
	ID         int64  `json:"id"`
	JID        string `json:"jid"`
	Name       string `json:"name"`
	IsGroup    bool   `json:"isGroup"`
	IsArchived bool   `json:"isArchived"`
	// Unread is -1 for a chat marked unread by hand.
	Unread        int        `json:"unread"`
	LastMessageAt *time.Time `json:"lastMessageAt,omitempty"`
	// Phone is digits only; empty for groups and contacts whose number WhatsApp hides.
	Phone    string `json:"phone,omitempty"`
	IsSelf   bool   `json:"isSelf"`
	HasDraft bool   `json:"hasDraft"`
}

// IsAI reports whether the other side is an AI character rather than a person or group.
func (chat Chat) IsAI() bool { return strings.HasSuffix(chat.JID, "@bot") }

type Message struct {
	ID     int64     `json:"id"`
	SentAt time.Time `json:"sentAt"`
	FromMe bool      `json:"fromMe"`
	Sender string    `json:"sender"`
	Text   string    `json:"text"`
}

type SentMessage struct {
	ChatID           int64
	Text             string
	HasReachedServer bool
}
