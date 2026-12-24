package whatsapp

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// openFixture creates the slice of WhatsApp's databases that the store reads.
func openFixture(t *testing.T, chatRows string) *Store {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "Group Containers")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	writeDatabase(t, filepath.Join(folder, "ChatStorage.sqlite"), `
		CREATE TABLE ZWACHATSESSION (Z_PK INTEGER PRIMARY KEY, ZCONTACTJID VARCHAR, ZPARTNERNAME VARCHAR, ZSESSIONTYPE INTEGER,
			ZARCHIVED INTEGER, ZUNREADCOUNT INTEGER, ZLASTMESSAGEDATE TIMESTAMP, ZSAVEDINPUT VARCHAR, ZREMOVED INTEGER,
			ZHIDDEN INTEGER, ZLASTMESSAGE INTEGER);
		CREATE TABLE ZWAMESSAGE (Z_PK INTEGER PRIMARY KEY, ZCHATSESSION INTEGER, ZMESSAGEDATE TIMESTAMP, ZISFROMME INTEGER,
			ZMESSAGETYPE INTEGER, ZTEXT VARCHAR, ZMEDIAITEM INTEGER, ZGROUPMEMBER INTEGER, ZSORT INTEGER, ZMESSAGESTATUS INTEGER);
		CREATE TABLE ZWAMEDIAITEM (Z_PK INTEGER PRIMARY KEY, ZTITLE VARCHAR, ZVCARDNAME VARCHAR);
		CREATE TABLE ZWAGROUPMEMBER (Z_PK INTEGER PRIMARY KEY, ZMEMBERJID VARCHAR, ZCONTACTNAME VARCHAR);
		CREATE TABLE ZWAPROFILEPUSHNAME (Z_PK INTEGER PRIMARY KEY, ZJID VARCHAR, ZPUSHNAME VARCHAR);`+chatRows)
	writeDatabase(t, filepath.Join(folder, "LID.sqlite"), `
		CREATE TABLE ZWAZACCOUNT (ZIDENTIFIER VARCHAR, ZPHONENUMBER VARCHAR);
		INSERT INTO ZWAZACCOUNT VALUES ('10@lid', '8801700000010');`)
	writeDatabase(t, filepath.Join(folder, "ContactsV2.sqlite"), `
		CREATE TABLE ZWAADDRESSBOOKCONTACT (ZLID VARCHAR, ZWHATSAPPID VARCHAR, ZFULLNAME VARCHAR);
		INSERT INTO ZWAADDRESSBOOKCONTACT VALUES ('20@lid', NULL, 'Karim Saved');`)
	store, err := OpenStore(folder)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func writeDatabase(t *testing.T, path, statements string) {
	t.Helper()
	database, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := database.Exec(statements); err != nil {
		t.Fatal(err)
	}
}

func chatNames(chats []Chat) []string {
	var names []string
	for _, chat := range chats {
		names = append(names, chat.Name)
	}
	return names
}

func TestChatsListsVisibleChatsWithPinnedFirst(t *testing.T) {
	store := openFixture(t, `
		INSERT INTO ZWACHATSESSION VALUES (1, '10@lid', 'Older', 0, 0, 0, 100, '{"text":""}', 0, 0, NULL);
		INSERT INTO ZWACHATSESSION VALUES (2, '2@g.us', 'Newer', 1, 0, 3, 200, '{"text":"half written"}', 0, 0, NULL);
		INSERT INTO ZWACHATSESSION VALUES (3, '3@lid', 'Hidden', 0, 0, 0, 300, NULL, 0, 1, NULL);
		INSERT INTO ZWACHATSESSION VALUES (4, '4@lid', 'Deleted', 0, 0, 0, 300, NULL, 1, 0, NULL);
		INSERT INTO ZWACHATSESSION VALUES (5, '5@newsletter', 'Channel', 5, 0, 0, 300, NULL, 0, 0, NULL);
		INSERT INTO ZWACHATSESSION VALUES (6, '6@g.us', 'Pinned', 1, 0, 0, 220898664000, NULL, 0, 0, 8);
		INSERT INTO ZWAMESSAGE VALUES (8, 6, 60, 1, 0, 'hi', NULL, NULL, 1, 1);`)

	chats, err := store.Chats()

	if err != nil {
		t.Fatal(err)
	}
	if got, want := chatNames(chats), []string{"Pinned", "Newer", "Older"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
	if want := time.Date(2001, 1, 1, 0, 1, 0, 0, time.UTC); !chats[0].LastMessageAt.Equal(want) {
		t.Errorf("pinned chat date = %v, want %v", chats[0].LastMessageAt, want)
	}
	for index, want := range []bool{false, true, false} {
		hasDraft, err := store.HasDraft(chats[index])
		if err != nil || hasDraft != want || chats[index].HasDraft != want {
			t.Errorf("%s: HasDraft = %v, %v; want %v", chats[index].Name, hasDraft, err, want)
		}
	}
	if chats[1].Phone != "" || chats[2].Phone != "8801700000010" {
		t.Errorf("phones = %q, %q", chats[1].Phone, chats[2].Phone)
	}
}

func TestMessagesAreLatestOldestFirstWithSenderNames(t *testing.T) {
	store := openFixture(t, `
		INSERT INTO ZWAGROUPMEMBER VALUES (7, '20@lid', 'karim profile');
		INSERT INTO ZWAMEDIAITEM VALUES (5, 'our trip', NULL);
		INSERT INTO ZWAMESSAGE VALUES (1, 1, 10, 0, 0, 'too old', NULL, 7, 1, 0);
		INSERT INTO ZWAMESSAGE VALUES (2, 1, 20, 0, 1, NULL, 5, 7, 2, 0);
		INSERT INTO ZWAMESSAGE VALUES (3, 1, 30, 0, 6, '20@lid', NULL, 7, 3, 0);
		INSERT INTO ZWAMESSAGE VALUES (4, 1, 40, 1, 0, 'nice', NULL, NULL, 4, 1);
		INSERT INTO ZWAMESSAGE VALUES (5, 1, 50, 1, 59, NULL, NULL, NULL, 5, 1);
		INSERT INTO ZWAMESSAGE VALUES (6, 1, 60, 1, 999, NULL, NULL, NULL, 6, 1);
		INSERT INTO ZWAMESSAGE VALUES (8, 1, 80, 1, 87, NULL, NULL, NULL, 8, 8);
		INSERT INTO ZWAMESSAGE VALUES (7, 1, 70, 0, 14, '3A893871CE', NULL, 7, 7, 0);`)

	messages, err := store.Messages(Chat{ID: 1, IsGroup: true}, 5)

	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, message := range messages {
		lines = append(lines, message.Sender+": "+message.Text)
	}
	want := []string{"Karim Saved: [image] our trip", "Me: nice", "Me: [call]", "Me: [unsupported message type 999]", "Karim Saved: [deleted]"}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("got  %q\nwant %q", lines, want)
	}
}

func TestSharesNameSeesEverythingSearchCanShow(t *testing.T) {
	store := openFixture(t, `
		INSERT INTO ZWACHATSESSION VALUES (1, '1@g.us', 'Office', 1, 0, 0, 1, NULL, 0, 0, NULL);
		INSERT INTO ZWACHATSESSION VALUES (2, '2@g.us', 'office', 4, 0, 0, 1, NULL, 0, 0, NULL);
		INSERT INTO ZWACHATSESSION VALUES (3, '3@g.us', 'Karim Saved', 1, 0, 0, 1, NULL, 0, 0, NULL);
		INSERT INTO ZWACHATSESSION VALUES (4, '4@g.us', 'Family', 1, 0, 0, 1, NULL, 0, 0, NULL);
		INSERT INTO ZWACHATSESSION VALUES (5, '5@g.us', 'Family', 1, 0, 0, 1, NULL, 1, 0, NULL);`)
	cases := []struct {
		reason string
		chat   Chat
		want   bool
	}{
		{"a community has the same name", Chat{ID: 1, JID: "1@g.us", Name: "Office"}, true},
		{"a saved contact has the same name", Chat{ID: 3, JID: "3@g.us", Name: "Karim Saved"}, true},
		{"the matching contact is this chat", Chat{ID: 3, JID: "20@lid", Name: "Karim Saved"}, false},
		{"only a deleted chat has the same name", Chat{ID: 4, JID: "4@g.us", Name: "Family"}, false},
	}
	for _, c := range cases {
		got, err := store.SharesName(c.chat)
		if err != nil || got != c.want {
			t.Errorf("%s: got %v, %v", c.reason, got, err)
		}
	}
}

func TestSentByMeAfterReportsOnlyMyNewMessages(t *testing.T) {
	store := openFixture(t, `
		INSERT INTO ZWAMESSAGE VALUES (1, 9, 10, 1, 0, 'before', NULL, NULL, 1, 1);
		INSERT INTO ZWAMESSAGE VALUES (2, 9, 20, 0, 0, 'theirs', NULL, NULL, 2, 0);
		INSERT INTO ZWAMESSAGE VALUES (3, 9, 30, 1, 0, 'mine', NULL, NULL, 3, 0);`)

	sent, err := store.SentByMeAfter(1)

	if err != nil {
		t.Fatal(err)
	}
	if want := []SentMessage{{ChatID: 9, Text: "mine"}}; !reflect.DeepEqual(sent, want) {
		t.Errorf("got %+v, want %+v", sent, want)
	}
}
