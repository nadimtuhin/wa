package whatsapp

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

const (
	sharedFolder    = "Library/Group Containers/group.net.whatsapp.WhatsApp.shared"
	preferencesFile = "Library/Preferences/group.net.whatsapp.WhatsApp.shared.plist"
)

// appleEpoch is where WhatsApp's timestamps start counting.
var appleEpoch = time.Date(2001, time.January, 1, 0, 0, 0, 0, time.UTC)

type contact struct {
	jids []string
	name string
}

// Store is a read-only view of WhatsApp's databases.
type Store struct {
	chatStorage *sql.DB
	phoneByLID  map[string]string
	contacts    []contact
	ownJID      string
}

func DefaultFolder() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, sharedFolder), nil
}

func OpenStore(folder string) (*Store, error) {
	chatStorage, err := openReadOnly(filepath.Join(folder, "ChatStorage.sqlite"))
	if err != nil {
		return nil, err
	}
	phoneByLID, err := loadPhones(filepath.Join(folder, "LID.sqlite"))
	if err != nil {
		return nil, err
	}
	contacts, err := loadContacts(filepath.Join(folder, "ContactsV2.sqlite"))
	if err != nil {
		return nil, err
	}
	return &Store{
		chatStorage: chatStorage,
		phoneByLID:  phoneByLID,
		contacts:    contacts,
		ownJID:      loadOwnJID(filepath.Join(folder, preferencesFile)),
	}, nil
}

// openReadOnly honours the write-ahead log, so messages that arrived seconds ago are included.
func openReadOnly(path string) (*sql.DB, error) {
	address := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_busy_timeout=3000"}
	database, err := sql.Open("sqlite3", address.String())
	if err != nil {
		return nil, err
	}
	if err := database.Ping(); err != nil {
		return nil, fmt.Errorf("cannot open %s (is WhatsApp installed, and does this terminal have Full Disk Access?): %w", path, err)
	}
	return database, nil
}

// Chats lists chats in the app's order: pinned, then newest first.
// Hidden chats, channels and status updates are left out.
func (store *Store) Chats() ([]Chat, error) {
	// Pinned chats have a ZLASTMESSAGEDATE thousands of years ahead: good for sorting, wrong for showing.
	rows, err := store.chatStorage.Query(`
		SELECT chat.Z_PK, ZCONTACTJID, COALESCE(ZPARTNERNAME, ZCONTACTJID), ZSESSIONTYPE = 1, COALESCE(ZARCHIVED, 0) = 1,
		       COALESCE(ZUNREADCOUNT, 0), CAST(last.ZMESSAGEDATE AS REAL), COALESCE(ZSAVEDINPUT, '')
		FROM ZWACHATSESSION chat
		LEFT JOIN ZWAMESSAGE last ON last.Z_PK = chat.ZLASTMESSAGE
		WHERE ZSESSIONTYPE IN (0, 1) AND ZREMOVED = 0 AND COALESCE(ZHIDDEN, 0) = 0 AND ZCONTACTJID IS NOT NULL
		ORDER BY ZLASTMESSAGEDATE DESC`)
	if err != nil {
		return nil, layoutError(err)
	}
	defer rows.Close()

	chats := []Chat{}
	for rows.Next() {
		var chat Chat
		var lastMessageAt sql.NullFloat64
		var savedInput string
		err := rows.Scan(&chat.ID, &chat.JID, &chat.Name, &chat.IsGroup, &chat.IsArchived,
			&chat.Unread, &lastMessageAt, &savedInput)
		if err != nil {
			return nil, layoutError(err)
		}
		if lastMessageAt.Valid {
			date := fromAppleTime(lastMessageAt.Float64)
			chat.LastMessageAt = &date
		}
		chat.Phone = store.phone(chat.JID)
		chat.IsSelf = chat.JID == store.ownJID
		chat.Name = displayName(chat)
		chat.HasDraft = containsDraftText(savedInput)
		chats = append(chats, chat)
	}
	return chats, rows.Err()
}

// Messages returns the latest messages of one chat, oldest first. Group events such as
// "X joined" (types 6 and 10) and entries the app itself never shows (76, and 87 in AI chats) are left out.
func (store *Store) Messages(chat Chat, limit int) ([]Message, error) {
	rows, err := store.chatStorage.Query(`
		SELECT message.Z_PK, CAST(message.ZMESSAGEDATE AS REAL), message.ZISFROMME = 1, message.ZMESSAGETYPE,
		       COALESCE(message.ZTEXT, ''), COALESCE(media.ZTITLE, ''), COALESCE(media.ZVCARDNAME, ''),
		       COALESCE(member.ZMEMBERJID, ''), COALESCE(member.ZCONTACTNAME, ''),
		       COALESCE((SELECT ZPUSHNAME FROM ZWAPROFILEPUSHNAME WHERE ZJID = member.ZMEMBERJID LIMIT 1), '')
		FROM ZWAMESSAGE message
		LEFT JOIN ZWAMEDIAITEM media ON media.Z_PK = message.ZMEDIAITEM
		LEFT JOIN ZWAGROUPMEMBER member ON member.Z_PK = message.ZGROUPMEMBER
		WHERE message.ZCHATSESSION = ? AND message.ZMESSAGETYPE NOT IN (6, 10, 76, 87)
		ORDER BY message.ZSORT DESC, message.Z_PK DESC
		LIMIT ?`, chat.ID, limit)
	if err != nil {
		return nil, layoutError(err)
	}
	defer rows.Close()

	messages := []Message{}
	for rows.Next() {
		var message Message
		var sentAt float64
		var messageType int
		var text, caption, contactName, memberJID, memberName, profileName string
		err := rows.Scan(&message.ID, &sentAt, &message.FromMe, &messageType,
			&text, &caption, &contactName, &memberJID, &memberName, &profileName)
		if err != nil {
			return nil, layoutError(err)
		}
		message.SentAt = fromAppleTime(sentAt)
		message.Text = Clean(describeMessage(messageType, text, caption, contactName))
		message.Sender = "Me"
		if !message.FromMe {
			message.Sender = store.senderName(chat, memberJID, memberName, profileName)
		}
		messages = append(messages, message)
	}
	slices.Reverse(messages)
	return messages, rows.Err()
}

// SharesName reports whether anything else WhatsApp's search can show has this chat's name:
// chats, hidden chats, communities, channels and saved contacts.
func (store *Store) SharesName(chat Chat) (bool, error) {
	rows, err := store.chatStorage.Query(
		`SELECT ZPARTNERNAME FROM ZWACHATSESSION WHERE Z_PK <> ? AND ZREMOVED = 0 AND ZPARTNERNAME IS NOT NULL`, chat.ID)
	if err != nil {
		return false, layoutError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return false, layoutError(err)
		}
		if sameName(name, chat.Name) {
			return true, nil
		}
	}
	isSomeoneElse := func(person contact) bool {
		return sameName(person.name, chat.Name) && !slices.Contains(person.jids, chat.JID)
	}
	return slices.ContainsFunc(store.contacts, isSomeoneElse), rows.Err()
}

func (store *Store) HasDraft(chat Chat) (bool, error) {
	var savedInput string
	err := store.chatStorage.QueryRow(
		`SELECT COALESCE(ZSAVEDINPUT, '') FROM ZWACHATSESSION WHERE Z_PK = ?`, chat.ID).Scan(&savedInput)
	return containsDraftText(savedInput), layoutError(err)
}

func (store *Store) NewestMessageID() (int64, error) {
	var id int64
	err := store.chatStorage.QueryRow(`SELECT COALESCE(MAX(Z_PK), 0) FROM ZWAMESSAGE`).Scan(&id)
	return id, layoutError(err)
}

func (store *Store) SentByMeAfter(messageID int64) ([]SentMessage, error) {
	rows, err := store.chatStorage.Query(`
		SELECT COALESCE(ZCHATSESSION, 0), ZTEXT, COALESCE(ZMESSAGESTATUS, 0) > 0 FROM ZWAMESSAGE
		WHERE Z_PK > ? AND ZISFROMME = 1 AND ZTEXT IS NOT NULL ORDER BY Z_PK`, messageID)
	if err != nil {
		return nil, layoutError(err)
	}
	defer rows.Close()

	var sent []SentMessage
	for rows.Next() {
		var message SentMessage
		if err := rows.Scan(&message.ChatID, &message.Text, &message.HasReachedServer); err != nil {
			return nil, layoutError(err)
		}
		sent = append(sent, message)
	}
	return sent, rows.Err()
}

func displayName(chat Chat) string {
	// The database calls this chat "You"; the app shows this name.
	if chat.IsSelf {
		return "My notes (You)"
	}
	if name := Clean(chat.Name); name != "" {
		return name
	}
	return chat.JID
}

func (store *Store) phone(jid string) string {
	if user, isPhone := strings.CutSuffix(jid, "@s.whatsapp.net"); isPhone {
		return user
	}
	return store.phoneByLID[jid]
}

func (store *Store) senderName(chat Chat, memberJID, memberName, profileName string) string {
	if !chat.IsGroup {
		return chat.Name
	}
	if memberJID == "" {
		return "Unknown"
	}
	for _, name := range []string{store.contactName(memberJID), memberName, profileName} {
		if name != "" {
			return Clean(name)
		}
	}
	if phone := store.phone(memberJID); phone != "" {
		return "+" + phone
	}
	return memberJID
}

func (store *Store) contactName(jid string) string {
	for _, person := range store.contacts {
		if slices.Contains(person.jids, jid) {
			return person.name
		}
	}
	return ""
}

func loadPhones(path string) (map[string]string, error) {
	pairs, err := queryStrings(path, `
		SELECT ZIDENTIFIER, ZPHONENUMBER, '' FROM ZWAZACCOUNT
		WHERE ZIDENTIFIER IS NOT NULL AND ZPHONENUMBER IS NOT NULL`)
	phones := map[string]string{}
	for _, pair := range pairs {
		phones[pair[0]] = onlyDigits(pair[1])
	}
	return phones, err
}

func loadContacts(path string) ([]contact, error) {
	rows, err := queryStrings(path, `
		SELECT COALESCE(ZLID, ''), COALESCE(ZWHATSAPPID, ''), ZFULLNAME FROM ZWAADDRESSBOOKCONTACT
		WHERE ZFULLNAME IS NOT NULL`)
	var contacts []contact
	for _, row := range rows {
		contacts = append(contacts, contact{jids: row[:2], name: row[2]})
	}
	return contacts, err
}

func queryStrings(path, query string) ([][3]string, error) {
	database, err := openReadOnly(path)
	if err != nil {
		return nil, err
	}
	defer database.Close()
	rows, err := database.Query(query)
	if err != nil {
		return nil, layoutError(err)
	}
	defer rows.Close()

	var results [][3]string
	for rows.Next() {
		var row [3]string
		if err := rows.Scan(&row[0], &row[1], &row[2]); err != nil {
			return nil, layoutError(err)
		}
		results = append(results, row)
	}
	return results, rows.Err()
}

// loadOwnJID returns "" when unknown; then the "message yourself" chat is treated like any other.
func loadOwnJID(preferences string) string {
	output, err := exec.Command("/usr/bin/plutil", "-extract", "LastOwnJabberID", "raw", preferences).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func containsDraftText(savedInput string) bool {
	if savedInput == "" {
		return false
	}
	var draft struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(savedInput), &draft); err != nil {
		return true
	}
	return draft.Text != ""
}

func fromAppleTime(seconds float64) time.Time {
	return appleEpoch.Add(time.Duration(seconds * float64(time.Second))).Truncate(time.Second)
}

func layoutError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("reading WhatsApp's database failed (its layout may have changed): %w", err)
}
