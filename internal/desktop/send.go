package desktop

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/nadimtuhin/wa/internal/whatsapp"
)

// UncertainError means Send was pressed, so the message may be out: sending again could duplicate it.
type UncertainError struct{ reason error }

func (e UncertainError) Error() string { return "do not resend yet: " + e.reason.Error() }
func (e UncertainError) Unwrap() error { return e.reason }

type openChat struct {
	header string
	// isFromMessageList is true when WhatsApp shows no header, as in AI chats.
	isFromMessageList bool
	composerText      string
}

// screen is what sending needs from the WhatsApp window.
type screen interface {
	hasDialogOpen() (bool, error)
	isShowing(identifier string) (bool, error)
	textOnScreen() (string, error)
	openChat() (openChat, error)
	openLink(link string) error
	openFromList(chat whatsapp.Chat) error
	fillComposer(text string, check func(openChat) error) error
	pressSend(check func(openChat) error) (isPressed bool, err error)
}

// records is what sending needs from WhatsApp's database.
type records interface {
	HasDraft(chat whatsapp.Chat) (bool, error)
	SharesName(chat whatsapp.Chat) (bool, error)
	NewestMessageID() (int64, error)
	SentByMeAfter(messageID int64) ([]whatsapp.SentMessage, error)
}

type sender struct {
	app      screen
	store    records
	patience time.Duration
}

// Send sends text through the desktop app, then confirms it from the message WhatsApp stored.
// reachedServer is false when WhatsApp accepted the message but is still trying to deliver it.
func Send(text string, chat whatsapp.Chat, store *whatsapp.Store) (reachedServer bool, err error) {
	release, err := waitForTurn()
	if err != nil {
		return false, err
	}
	defer release()
	restoreFocus := rememberFocus()
	defer restoreFocus()

	app, err := connect()
	if err != nil {
		return false, err
	}
	return sender{app: app, store: store, patience: 10 * time.Second}.send(text, chat)
}

func (s sender) send(text string, chat whatsapp.Chat) (reachedServer bool, err error) {
	lastMessageID, err := s.prepare(text, chat)
	if err != nil {
		return false, fmt.Errorf("not sent: %w", err)
	}
	isPressed, pressError := s.app.pressSend(func(open openChat) error { return checkReady(open, text, chat) })
	if !isPressed {
		return false, fmt.Errorf("not sent: %w", pressError)
	}
	// macOS can report a failed press that did work, so the database decides.
	return s.confirm(text, chat, lastMessageID, pressError)
}

func (s sender) prepare(text string, chat whatsapp.Chat) (lastMessageID int64, err error) {
	if err := s.refuseIfBusy(chat); err != nil {
		return 0, err
	}
	if chat.Phone != "" {
		err = s.app.openLink(phoneLink(text, chat.Phone))
	} else {
		err = s.prefillFromList(text, chat)
	}
	if err != nil {
		return 0, err
	}
	if err := s.waitForReady(text, chat); err != nil {
		return 0, err
	}
	return s.store.NewestMessageID()
}

// refuseIfBusy protects unsent drafts, which moving between chats from here can lose.
func (s sender) refuseIfBusy(chat whatsapp.Chat) error {
	isDialogOpen, err := s.app.hasDialogOpen()
	if err != nil {
		return err
	}
	if isDialogOpen {
		return errors.New("WhatsApp has a dialog open. Close it and try again")
	}
	// Read now rather than from chat, which may be older than a wait for another send.
	hasDraft, err := s.store.HasDraft(chat)
	if err != nil {
		return err
	}
	if hasDraft {
		return errDraft
	}
	textOnScreen, err := s.app.textOnScreen()
	if err != nil {
		return err
	}
	if textOnScreen != "" {
		return errDraft
	}
	return nil
}

// padding is blank lines after the text in the message box. WhatsApp drops them when sending.
const padding = "\n\n\n"

var errDraft = errors.New("there is an unsent draft in WhatsApp. Send or clear it first")

func phoneLink(text, phone string) string {
	// QueryEscape writes a space as "+", which WhatsApp would show literally.
	encodedText := strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
	return "whatsapp://send?phone=" + phone + "&text=" + encodedText
}

func (s sender) prefillFromList(text string, chat whatsapp.Chat) error {
	// The list may show only some of the chats sharing a name, so what it shows cannot prove uniqueness.
	sharesName, err := s.store.SharesName(chat)
	if err != nil {
		return err
	}
	if sharesName {
		return fmt.Errorf("something else in WhatsApp is also called %q and its chat list cannot tell them apart. Rename one first", chat.Name)
	}
	open, err := s.app.openChat()
	isAlreadyOpen := err == nil && checkHeader(open, chat) == nil
	if !isAlreadyOpen {
		if err := s.app.openFromList(chat); err != nil {
			return err
		}
	}
	if err := s.waitFor(func(open openChat) error { return checkHeader(open, chat) }); err != nil {
		return err
	}
	textOnScreen, err := s.app.textOnScreen()
	if err != nil {
		return err
	}
	if textOnScreen != "" {
		return errDraft
	}
	// A button left over from cleared text would not prove that WhatsApp noticed the new text.
	hasSendButton, err := s.app.isShowing(sendButton)
	if err != nil {
		return err
	}
	if hasSendButton {
		return errors.New("WhatsApp shows its Send button for an empty message. Type a letter there, delete it, and try again")
	}
	return s.app.fillComposer(text, func(open openChat) error {
		if open.composerText != "" {
			return errDraft
		}
		return checkHeader(open, chat)
	})
}

func (s sender) waitForReady(text string, chat whatsapp.Chat) error {
	return s.waitFor(func(open openChat) error {
		hasSendButton, err := s.app.isShowing(sendButton)
		if err != nil {
			return err
		}
		if !hasSendButton {
			return errors.New("WhatsApp's Send button did not appear")
		}
		return checkReady(open, text, chat)
	})
}

// waitFor retries check until it passes, and returns its last complaint if it never does.
func (s sender) waitFor(check func(openChat) error) error {
	var complaint error
	waitUntil(s.patience, func() bool {
		open, err := s.app.openChat()
		if err == nil {
			err = check(open)
		}
		complaint = err
		return err == nil
	})
	return complaint
}

func checkHeader(open openChat, chat whatsapp.Chat) error {
	// Otherwise an AI chat could pass for a group or person with the same name.
	if open.isFromMessageList && !chat.IsAI() {
		return fmt.Errorf("WhatsApp is showing an AI chat, or no chat title, instead of %q", chat.Name)
	}
	if !whatsapp.HeaderMatches(open.header, chat) {
		return fmt.Errorf("WhatsApp is showing %q instead of %q", whatsapp.Clean(open.header), chat.Name)
	}
	return nil
}

func checkReady(open openChat, text string, chat whatsapp.Chat) error {
	if err := checkHeader(open, chat); err != nil {
		return err
	}
	if !whatsapp.SameText(strings.TrimSuffix(open.composerText, padding), text) {
		return fmt.Errorf("the message box does not hold exactly your text. Check %q for leftover text", chat.Name)
	}
	return nil
}

func (s sender) confirm(text string, chat whatsapp.Chat, lastMessageID int64, pressError error) (reachedServer bool, err error) {
	var inThisChat, inOtherChat *whatsapp.SentMessage
	var readError error
	refresh := func() {
		sent, err := s.store.SentByMeAfter(lastMessageID)
		readError = err
		for _, message := range sent {
			if !whatsapp.SameText(message.Text, text) {
				continue
			}
			if message.ChatID == chat.ID {
				inThisChat = &message
			} else {
				inOtherChat = &message
			}
		}
	}

	if waitUntil(s.patience, func() bool { refresh(); return inThisChat != nil }) {
		return waitUntil(s.patience, func() bool { refresh(); return inThisChat.HasReachedServer }), nil
	}
	if inOtherChat != nil {
		return false, UncertainError{fmt.Errorf("the message may have gone to a different chat than %q (%s). Check WhatsApp", chat.Name, chat.JID)}
	}
	notStored := errors.New("Send was pressed but the message is not in WhatsApp's database. Check the chat")
	return false, UncertainError{errors.Join(notStored, pressError, readError)}
}
