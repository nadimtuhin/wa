package desktop

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/nadimtuhin/wa/internal/whatsapp"
)

var (
	rahim  = whatsapp.Chat{ID: 1, JID: "1@lid", Name: "Rahim", Phone: "8801700000001"}
	family = whatsapp.Chat{ID: 2, JID: "2@g.us", Name: "Family", IsGroup: true}
)

// fakeWhatsApp stands in for both the window and the database.
type fakeWhatsApp struct {
	open           openChat
	isDialogOpen   bool
	readError      error
	titleError     error
	searchError    error
	hasDraft       bool
	hasStaleButton bool

	headerAfterOpening   string
	composerAfterOpening string
	opensAIChat          bool
	headerBeforeFill     string
	headerBeforePress    string
	pressError           error
	sharesName           bool
	storedAfterPress     []whatsapp.SentMessage

	opened, filled, pressed bool
}

func (f *fakeWhatsApp) hasDialogOpen() (bool, error) { return f.isDialogOpen, nil }
func (f *fakeWhatsApp) isShowing(string) (bool, error) {
	return f.open.composerText != "" || f.hasStaleButton, f.searchError
}
func (f *fakeWhatsApp) textOnScreen() (string, error) {
	return f.open.composerText, errors.Join(f.readError, f.searchError)
}
func (f *fakeWhatsApp) openChat() (openChat, error) {
	return f.open, errors.Join(f.readError, f.titleError)
}

func (f *fakeWhatsApp) openLink(link string) error {
	parsed, err := url.Parse(link)
	f.opened = true
	f.titleError = nil
	f.open = openChat{header: f.headerAfterOpening, composerText: parsed.Query().Get("text")}
	return err
}

func (f *fakeWhatsApp) openFromList(whatsapp.Chat) error {
	f.opened = true
	f.open = openChat{header: f.headerAfterOpening, isFromMessageList: f.opensAIChat, composerText: f.composerAfterOpening}
	return nil
}

func (f *fakeWhatsApp) fillComposer(text string, check func(openChat) error) error {
	if f.headerBeforeFill != "" {
		f.open.header = f.headerBeforeFill
	}
	if err := check(f.open); err != nil {
		return err
	}
	f.filled = true
	f.open.composerText = text + padding
	return nil
}

func (f *fakeWhatsApp) pressSend(check func(openChat) error) (bool, error) {
	if f.headerBeforePress != "" {
		f.open.header = f.headerBeforePress
	}
	if err := check(f.open); err != nil {
		return false, err
	}
	f.pressed = true
	return true, f.pressError
}

func (f *fakeWhatsApp) HasDraft(whatsapp.Chat) (bool, error)   { return f.hasDraft, nil }
func (f *fakeWhatsApp) SharesName(whatsapp.Chat) (bool, error) { return f.sharesName, nil }
func (f *fakeWhatsApp) NewestMessageID() (int64, error)        { return 0, nil }
func (f *fakeWhatsApp) SentByMeAfter(int64) ([]whatsapp.SentMessage, error) {
	if !f.pressed {
		return nil, nil
	}
	return f.storedAfterPress, nil
}

func (f *fakeWhatsApp) send(text string, chat whatsapp.Chat) (bool, error) {
	return sender{app: f, store: f, patience: 5 * time.Millisecond}.send(text, chat)
}

func TestSendDeliversByLinkAndFromList(t *testing.T) {
	for _, chat := range []whatsapp.Chat{rahim, family} {
		app := &fakeWhatsApp{
			headerAfterOpening: chat.Name,
			storedAfterPress:   []whatsapp.SentMessage{{ChatID: chat.ID, Text: "hi", HasReachedServer: true}},
		}

		reachedServer, err := app.send("hi", chat)

		if err != nil || !reachedServer {
			t.Errorf("%s: reachedServer = %v, err = %v", chat.Name, reachedServer, err)
		}
	}
}

func TestSendNeverPressesWhenSomethingIsOff(t *testing.T) {
	cases := map[string]struct {
		chat whatsapp.Chat
		app  fakeWhatsApp
		want string
	}{
		"dialog open":              {rahim, fakeWhatsApp{isDialogOpen: true}, "dialog"},
		"draft on screen":          {rahim, fakeWhatsApp{open: openChat{composerText: "half"}}, "draft"},
		"draft saved in database":  {rahim, fakeWhatsApp{hasDraft: true}, "draft"},
		"draft in the opened chat": {family, fakeWhatsApp{headerAfterOpening: "Family", composerAfterOpening: "half"}, "draft"},
		"composer unreadable":      {rahim, fakeWhatsApp{readError: errors.New("busy")}, "busy"},
		"window search failed":     {rahim, fakeWhatsApp{searchError: errors.New("busy")}, "busy"},
		"stale Send button":        {family, fakeWhatsApp{headerAfterOpening: "Family", hasStaleButton: true}, "empty message"},
		"name is shared":           {family, fakeWhatsApp{sharesName: true}, "also called"},
		"link opened another chat": {rahim, fakeWhatsApp{headerAfterOpening: "Karim"}, "instead of"},
		"list opened another":      {family, fakeWhatsApp{headerAfterOpening: "Family 2"}, "instead of"},
		"chat switched at the end": {rahim, fakeWhatsApp{headerAfterOpening: "Rahim", headerBeforePress: "Karim"}, "instead of"},
	}
	for name, c := range cases {
		_, err := c.app.send("hi", c.chat)

		if c.app.pressed {
			t.Errorf("%s: Send was pressed", name)
		}
		if err == nil || !strings.HasPrefix(err.Error(), "not sent: ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

func TestBusyWhatsAppIsLeftWhereItWas(t *testing.T) {
	cases := map[string]*fakeWhatsApp{
		"draft on screen":      {open: openChat{composerText: "half"}},
		"composer unreadable":  {readError: errors.New("busy")},
		"window search failed": {searchError: errors.New("busy")},
	}
	for name, app := range cases {
		app.send("hi", rahim)

		if app.opened || app.filled {
			t.Errorf("%s: WhatsApp must stay on the chat it was showing", name)
		}
	}
}

func TestAnUntitledScreenDoesNotBlockSendingToAnotherChat(t *testing.T) {
	app := &fakeWhatsApp{
		titleError:         errors.New("no title"),
		headerAfterOpening: "Rahim",
		storedAfterPress:   []whatsapp.SentMessage{{ChatID: rahim.ID, Text: "hi", HasReachedServer: true}},
	}

	if _, err := app.send("hi", rahim); err != nil {
		t.Error(err)
	}
}

func TestAnAIChatOnlyMatchesAnAITarget(t *testing.T) {
	ordinary := whatsapp.Chat{ID: 3, JID: "3@g.us", Name: "Helper", IsGroup: true}
	ai := whatsapp.Chat{ID: 4, JID: "4@bot", Name: "Helper"}

	app := &fakeWhatsApp{headerAfterOpening: "Helper", opensAIChat: true}
	app.send("hi", ordinary)
	if app.filled || app.pressed {
		t.Error("a group must not be confirmed by an AI chat with the same name")
	}

	app = &fakeWhatsApp{
		headerAfterOpening: "Helper",
		opensAIChat:        true,
		storedAfterPress:   []whatsapp.SentMessage{{ChatID: ai.ID, Text: "hi", HasReachedServer: true}},
	}
	if _, err := app.send("hi", ai); err != nil {
		t.Error(err)
	}
}

func TestNameFromMessageList(t *testing.T) {
	cases := map[string]string{
		"\u200eMessages in chat with Helper":     "Helper",
		"\u200eMessages in chat with Big Helper": "Big Helper",
		"Something else Helper":                  "",
		"":                                       "",
	}
	for label, want := range cases {
		if got := nameFromMessageList(label); got != want {
			t.Errorf("nameFromMessageList(%q) = %q, want %q", label, got, want)
		}
	}
}

func TestAnotherChatIsNeverFilled(t *testing.T) {
	app := &fakeWhatsApp{headerAfterOpening: "Family", headerBeforeFill: "Karim"}

	app.send("hi", family)

	if app.filled {
		t.Error("the chat changed before filling, so its message box must stay untouched")
	}
}

func TestLeftoverTextIsNeverSentAlong(t *testing.T) {
	open := openChat{header: "Rahim", composerText: "old text hi"}

	if err := checkReady(open, "hi", rahim); err == nil {
		t.Error("text other than the requested one must be refused")
	}
}

func TestFailedPressThatWorkedIsASuccess(t *testing.T) {
	app := &fakeWhatsApp{
		headerAfterOpening: "Rahim",
		pressError:         errors.New("timeout"),
		storedAfterPress:   []whatsapp.SentMessage{{ChatID: rahim.ID, Text: "hi", HasReachedServer: true}},
	}

	if _, err := app.send("hi", rahim); err != nil {
		t.Error(err)
	}
}

func TestSameTextFromAnotherDeviceDoesNotConfuseConfirmation(t *testing.T) {
	app := &fakeWhatsApp{
		headerAfterOpening: "Rahim",
		storedAfterPress: []whatsapp.SentMessage{
			{ChatID: 99, Text: "ok", HasReachedServer: true},
			{ChatID: rahim.ID, Text: "ok"},
		},
	}

	reachedServer, err := app.send("ok", rahim)

	if err != nil || reachedServer {
		t.Errorf("reachedServer = %v, err = %v; want queued without error", reachedServer, err)
	}
}

func TestPressedButUnprovenIsUncertain(t *testing.T) {
	cases := map[string][]whatsapp.SentMessage{
		"not stored":           nil,
		"stored in other chat": {{ChatID: 99, Text: "hi"}},
		"other text stored":    {{ChatID: rahim.ID, Text: "bye"}},
	}
	for name, stored := range cases {
		app := &fakeWhatsApp{headerAfterOpening: "Rahim", storedAfterPress: stored}

		_, err := app.send("hi", rahim)

		var uncertain UncertainError
		if !errors.As(err, &uncertain) {
			t.Errorf("%s: err = %v, want UncertainError", name, err)
		}
	}
}

func TestPhoneLinkKeepsTheTextIntact(t *testing.T) {
	text := "1+1=2 & 50% বাংলা 🙂\nsecond #line?"

	parsed, err := url.Parse(phoneLink(text, "8801700000001"))

	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.Query().Get("text"); got != text {
		t.Errorf("text = %q", got)
	}
	if got := parsed.Query().Get("phone"); got != "8801700000001" {
		t.Errorf("phone = %q", got)
	}
}

func TestOnlyTheExactTextIsReady(t *testing.T) {
	cases := map[string]bool{
		"hi":                  true,
		"hi" + padding:        true,
		"hi there" + padding:  false,
		"xhi" + padding:       false,
		padding:               false,
		"hi" + padding + "\n": false,
		" hi" + padding:       false,
		"":                    false,
	}
	for text, want := range cases {
		err := checkReady(openChat{header: "Family", composerText: text}, "hi", family)

		if (err == nil) != want {
			t.Errorf("%q: err = %v, want ready %v", text, err, want)
		}
	}
}

func TestAChatThatIsAlreadyOpenIsNotOpenedAgain(t *testing.T) {
	app := &fakeWhatsApp{
		open:             openChat{header: "Family"},
		storedAfterPress: []whatsapp.SentMessage{{ChatID: family.ID, Text: "hi", HasReachedServer: true}},
	}

	if _, err := app.send("hi", family); err != nil || app.opened {
		t.Errorf("err = %v, opened again = %v", err, app.opened)
	}
}
