package whatsapp

import (
	"strings"
	"testing"
)

var (
	rahim        = Chat{ID: 1, JID: "111@lid", Name: "Rahim", Phone: "8801700000001"}
	rahimTeam    = Chat{ID: 2, JID: "222@g.us", Name: "Rahim Team", IsGroup: true}
	general      = Chat{ID: 3, JID: "333@g.us", Name: "General", IsGroup: true}
	otherGeneral = Chat{ID: 4, JID: "444@g.us", Name: "General", IsGroup: true}
	allChats     = []Chat{rahim, rahimTeam, general, otherGeneral}
)

func TestFindChatAcceptsExactIdentities(t *testing.T) {
	cases := map[string]Chat{
		"rahim":             rahim,
		"+880 1700-000001":  rahim,
		"444@g.us":          otherGeneral,
		"\u200eRahim Team ": rahimTeam,
	}
	for query, want := range cases {
		got, err := FindChat(query, allChats)
		if err != nil || got.ID != want.ID {
			t.Errorf("FindChat(%q) = %+v, %v; want %s", query, got, err, want.JID)
		}
	}
}

func TestFindChatNeverGuesses(t *testing.T) {
	cases := map[string]string{
		"Rahi":           "Did you mean",
		"General":        "several chats",
		"Nobody":         "no chat called",
		"+8801799999999": "no chat called",
	}
	for query, wantError := range cases {
		_, err := FindChat(query, allChats)
		if err == nil || !strings.Contains(err.Error(), wantError) {
			t.Errorf("FindChat(%q) error = %v; want %q", query, err, wantError)
		}
	}
}

func TestHeaderMustBelongToTheTargetChat(t *testing.T) {
	unsaved := Chat{Name: "+880 1700-000005"}
	me := Chat{Name: "You", IsSelf: true}
	cases := []struct {
		header string
		chat   Chat
		want   bool
	}{
		{"\u200eRahim", rahim, true},
		{"Rahim Team", rahim, false},
		{"", rahim, false},
		{"+ 8 8 0,1 7 0 0,0 0 0 0 0 5", unsaved, true},
		{"+ 8 8 0,1 7 0 0,0 0 0 0 0 6", unsaved, false},
		{"\u200eMy notes (You)", me, true},
	}
	for _, c := range cases {
		if got := HeaderMatches(c.header, c.chat); got != c.want {
			t.Errorf("HeaderMatches(%q, %q) = %v", c.header, c.chat.Name, got)
		}
	}
}

func TestListRowMatchesPlainAndCommunityGroups(t *testing.T) {
	cases := []struct {
		label          string
		isCommunityRow bool
		want           bool
	}{
		{"General", false, true},
		{"Office, General", true, true},
		{"Office, General", false, false},
		{"General Chat", true, false},
		{"", false, false},
	}
	for _, c := range cases {
		if got := ListRowMatches(c.label, c.isCommunityRow, general); got != c.want {
			t.Errorf("ListRowMatches(%q, %v) = %v", c.label, c.isCommunityRow, got)
		}
	}
}

func TestEscapeCodesNeverReachTheTerminal(t *testing.T) {
	if got := SafeForTerminal("hi\x1b[2J\nthere"); got != "hi[2J\nthere" {
		t.Errorf("got %q", got)
	}
}

func TestSameTextIgnoresEncodingDifferences(t *testing.T) {
	if !SameText("caf\u00e9", "cafe\u0301") {
		t.Error("composed and decomposed accents should be equal")
	}
}

func TestAPhoneNumberNeverPicksAGroupNamedAfterIt(t *testing.T) {
	impostor := Chat{ID: 5, JID: "555@g.us", Name: "+8801700000001", IsGroup: true}

	got, err := FindChat("+8801700000001", append([]Chat{impostor}, allChats...))
	if err != nil || got.ID != rahim.ID {
		t.Errorf("with the contact listed: %+v, %v", got, err)
	}

	if got, err := FindChat("+8801700000001", []Chat{impostor}); err == nil {
		t.Errorf("without the contact listed: %+v", got)
	}
}

func TestUnsavedContactWithHiddenNumberIsFoundByItsShownNumber(t *testing.T) {
	unsaved := Chat{ID: 7, JID: "7@lid", Name: "+880 1700-000007"}

	if got, err := FindChat("+880 1700-000007", []Chat{unsaved}); err != nil || got.ID != unsaved.ID {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestEmptyNamesNeverMatch(t *testing.T) {
	blank := Chat{ID: 6, JID: "6@g.us"}
	for _, query := range []string{"", "  ", "\u200e"} {
		if got, err := FindChat(query, []Chat{blank}); err == nil {
			t.Errorf("FindChat(%q) = %+v", query, got)
		}
	}
	if HeaderMatches("", blank) {
		t.Error("a missing header must not count as a match")
	}
}
