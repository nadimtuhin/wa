// Package desktop drives the WhatsApp window through macOS Accessibility, without bringing it to the front.
package desktop

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework ApplicationServices
#include <stdlib.h>
#include "bridge.h"

static CFStringRef identifierAttribute(void) { return kAXIdentifierAttribute; }
static CFStringRef labelAttribute(void) { return kAXDescriptionAttribute; }
static CFStringRef valueAttribute(void) { return kAXValueAttribute; }
static CFStringRef roleAttribute(void) { return kAXRoleAttribute; }
*/
import "C"

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unsafe"

	"github.com/nadimtuhin/wa/internal/whatsapp"
)

const (
	bundleID = "net.whatsapp.WhatsApp"

	header       = "NavigationBar_HeaderViewButton"
	messageList  = "ChatMessagesTableView"
	composer     = "ChatBar_ComposerTextView"
	sendButton   = "ChatBar_SendButton"
	chatListView = "ChatListView_TableView"

	focusLimit = 2 * time.Second
)

var (
	errBusy       = errors.New("WhatsApp is not answering; it may be busy. Try again")
	errUnreadable = errors.New("WhatsApp's window could not be read")
)

// element is never released: a wa process lives for seconds, and holding on keeps every pointer valid.
type element C.AXUIElementRef

type window struct {
	process C.pid_t
	root    element
}

func connect() (window, error) {
	if !bool(C.waIsTrusted()) {
		return window{}, errors.New("this terminal needs Accessibility access: System Settings > Privacy & Security > Accessibility")
	}
	if app, isReady := runningWindow(); isReady {
		return app, nil
	}
	if err := openInBackground("-b", bundleID); err != nil {
		return window{}, err
	}
	var app window
	opened := waitUntil(20*time.Second, func() bool {
		var isReady bool
		app, isReady = runningWindow()
		return isReady
	})
	if !opened {
		return window{}, errors.New("WhatsApp did not open a window. Open it, check you are logged in, and try again")
	}
	return app, nil
}

func runningWindow() (window, bool) {
	id := C.CString(bundleID)
	defer C.free(unsafe.Pointer(id))
	process := C.waProcessID(id)
	if process == 0 {
		return window{}, false
	}
	app := window{process: process, root: element(C.AXUIElementCreateApplication(process))}
	return app, app.seesNow(chatListView) || app.seesNow(composer)
}

func openInBackground(arguments ...string) error {
	if err := exec.Command("/usr/bin/open", append([]string{"-g"}, arguments...)...).Run(); err != nil {
		return fmt.Errorf("macOS could not open WhatsApp: %w", err)
	}
	return nil
}

func (app window) openLink(link string) error { return openInBackground(link) }

func (app window) hasDialogOpen() (bool, error) {
	sheets, err := app.root.findAll(C.roleAttribute(), "AXSheet")
	return len(sheets) > 0, err
}

// isShowing returns an error, not false, when WhatsApp is too busy to tell.
func (app window) isShowing(identifier string) (bool, error) {
	found, err := app.withIdentifier(identifier)
	return len(found) > 0, err
}

// seesNow is for polling, where "cannot tell" just means "look again".
func (app window) seesNow(identifier string) bool {
	isShowing, err := app.isShowing(identifier)
	return err == nil && isShowing
}

// only finds an element that must exist exactly once, so parts of two windows are never mixed.
func (app window) only(identifier string) (element, error) {
	found, err := app.withIdentifier(identifier)
	if err != nil {
		return element(0), err
	}
	if len(found) != 1 {
		return element(0), fmt.Errorf("WhatsApp shows %d of %s instead of 1; close extra WhatsApp windows and check that you can write in this chat", len(found), identifier)
	}
	return found[0], nil
}

func (app window) press(identifier string) error {
	target, err := app.only(identifier)
	if err != nil {
		return err
	}
	return target.press()
}

// textOnScreen is what is typed in the message box, or "" when no chat you can write in is open.
func (app window) textOnScreen() (string, error) {
	composers, err := app.withIdentifier(composer)
	if err != nil {
		return "", err
	}
	text := ""
	for _, box := range composers {
		typed, err := box.read(C.valueAttribute())
		if err != nil {
			return "", err
		}
		text += typed
	}
	return text, nil
}

func (app window) openChat() (openChat, error) {
	_, _, chat, err := app.readOpenChat()
	return chat, err
}

// title names the open chat. AI chats have no header, but their message list carries the name.
type title struct {
	element       element
	isMessageList bool
}

func (app window) title() (title, error) {
	headers, err := app.withIdentifier(header)
	if err != nil {
		return title{}, err
	}
	if len(headers) > 0 {
		found, err := app.only(header)
		return title{element: found}, err
	}
	found, err := app.only(messageList)
	return title{element: found, isMessageList: true}, err
}

func (t title) name() (string, error) {
	label, err := t.element.read(C.labelAttribute())
	if err != nil || !t.isMessageList {
		return label, err
	}
	return nameFromMessageList(label), nil
}

// nameFromMessageList returns "" for any other wording, such as another language, so nothing gets sent.
func nameFromMessageList(label string) string {
	name, isFound := strings.CutPrefix(whatsapp.Clean(label), "Messages in chat with ")
	if !isFound {
		return ""
	}
	return name
}

func (app window) readOpenChat() (chatTitle title, composerElement element, chat openChat, err error) {
	if chatTitle, err = app.title(); err != nil {
		return
	}
	if composerElement, err = app.only(composer); err != nil {
		return
	}
	chat, err = readChat(chatTitle, composerElement)
	return
}

func readChat(chatTitle title, composerElement element) (openChat, error) {
	name, err := chatTitle.name()
	if err != nil {
		return openChat{}, err
	}
	text, err := composerElement.read(C.valueAttribute())
	return openChat{header: name, isFromMessageList: chatTitle.isMessageList, composerText: text}, err
}

// fillComposer sets the text directly and sends no keystrokes: in the background WhatsApp can hold
// those back and deliver them later, into another chat. A paste could likewise insert something private.
// WhatsApp notices a value set this way only when the box changes height, hence the padding.
func (app window) fillComposer(text string, check func(openChat) error) error {
	chatTitle, composerElement, _, err := app.readOpenChat()
	if err != nil {
		return err
	}
	if err := composerElement.press(); err != nil {
		return err
	}
	isFocused := func() bool { return bool(C.waIsFocused(C.AXUIElementRef(composerElement))) }
	if !waitUntil(focusLimit, isFocused) {
		return errors.New("WhatsApp's message box did not take focus")
	}

	// Checked on the very elements in use, to leave no time for a chat switch.
	chat, err := readChat(chatTitle, composerElement)
	if err != nil {
		return err
	}
	if err := check(chat); err != nil {
		return err
	}
	return composerElement.setValue(text + padding)
}

// pressSend finds every element first, so nothing slow happens between the check and the press.
// Once isPressed is true the message may be out, even if err is set.
func (app window) pressSend(check func(openChat) error) (isPressed bool, err error) {
	button, err := app.only(sendButton)
	if err != nil {
		return false, err
	}
	chatTitle, composerElement, _, err := app.readOpenChat()
	if err != nil {
		return false, err
	}
	chat, err := readChat(chatTitle, composerElement)
	if err != nil {
		return false, err
	}
	if err := check(chat); err != nil {
		return false, err
	}
	return true, button.press()
}

// openFromList opens a chat from the sidebar. The caller must check which chat opened.
func (app window) openFromList(chat whatsapp.Chat) error {
	return openFromList(app, chat, scrollTime)
}

func (app window) rows() ([]listRow, error) {
	list, err := app.only(chatListView)
	if err != nil {
		return nil, errors.New("WhatsApp's chat list is not showing. Close its search or settings and try again")
	}
	children, err := list.children()
	if err != nil {
		return nil, err
	}
	var rows []listRow
	for _, row := range children {
		if button, isFound := row.chatButton(); isFound {
			rows = append(rows, listRow{label: row.label(), isCommunityRow: row.role() == "AXGroup", row: row, button: button})
		}
	}
	return rows, nil
}

func (app window) scroll(isDown bool) error {
	list, err := app.only(chatListView)
	if err != nil {
		return err
	}
	// At either end WhatsApp may refuse; the caller notices that the rows stay the same.
	C.waScrollPage(C.AXUIElementRef(list), C.bool(isDown))
	return nil
}

// open reads the label again: a new message can move the list and reuse the row for another chat.
func (app window) open(row listRow) error {
	if row.row.label() != row.label {
		return errors.New("WhatsApp's chat list moved. Try again")
	}
	return row.button.press()
}

// chatButton is the row itself for most chats; the row of the open chat is an AXStaticText. A community group's row instead holds two
// buttons, and the one for the community (not the group) has an identifier.
func (e element) chatButton() (element, bool) {
	if role := e.role(); role == "AXButton" || role == "AXStaticText" {
		return e, true
	}
	children, _ := e.children()
	for _, child := range children {
		if child.role() == "AXButton" && child.identifier() == "" {
			return child, true
		}
	}
	return e, false
}

func (app window) withIdentifier(identifier string) ([]element, error) {
	return app.root.findAll(C.identifierAttribute(), identifier)
}

// findAll fails if WhatsApp stops answering midway: a partial search must not look like "not there".
func (e element) findAll(attribute C.CFStringRef, wanted string) ([]element, error) {
	value, err := e.read(attribute)
	if errors.Is(err, errBusy) {
		return nil, err
	}
	var found []element
	if err == nil && value == wanted {
		found = append(found, e)
	}
	children, err := e.children()
	if err != nil {
		return nil, err
	}
	for _, child := range children {
		inChild, err := child.findAll(attribute, wanted)
		if err != nil {
			return nil, err
		}
		found = append(found, inChild...)
	}
	return found, nil
}

func (e element) children() ([]element, error) {
	var list C.CFArrayRef
	if C.waCopyChildren(C.AXUIElementRef(e), &list) == C.kAXErrorCannotComplete {
		return nil, errBusy
	}
	if list == 0 {
		return nil, nil
	}
	children := make([]element, int(C.CFArrayGetCount(list)))
	for index := range children {
		children[index] = element(C.waChildAt(list, C.CFIndex(index)))
	}
	return children, nil
}

func (e element) press() error {
	if !bool(C.waPress(C.AXUIElementRef(e))) {
		return errors.New("WhatsApp did not accept the click")
	}
	return nil
}

func (e element) setValue(text string) error {
	value := C.CString(text)
	defer C.free(unsafe.Pointer(value))
	if !bool(C.waSetValue(C.AXUIElementRef(e), value)) {
		return errors.New("WhatsApp's message box did not accept the text")
	}
	return nil
}

func (e element) identifier() string { return e.readOrEmpty(C.identifierAttribute()) }
func (e element) label() string      { return e.readOrEmpty(C.labelAttribute()) }
func (e element) role() string       { return e.readOrEmpty(C.roleAttribute()) }

func (e element) readOrEmpty(name C.CFStringRef) string {
	text, _ := e.read(name)
	return text
}

func (e element) read(name C.CFStringRef) (string, error) {
	var text *C.char
	switch C.waCopyString(C.AXUIElementRef(e), name, &text) {
	case C.kAXErrorSuccess:
	case C.kAXErrorCannotComplete:
		return "", errBusy
	default:
		return "", errUnreadable
	}
	if text == nil {
		return "", nil
	}
	defer C.free(unsafe.Pointer(text))
	return C.GoString(text), nil
}

// waitUntil checks at least once, then about every 200ms.
func waitUntil(limit time.Duration, condition func() bool) bool {
	deadline := time.Now().Add(limit)
	for {
		if condition() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(min(200*time.Millisecond, limit/10))
	}
}
