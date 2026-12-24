// wa reads and sends WhatsApp messages through the WhatsApp desktop app.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nadimtuhin/wa/internal/desktop"
	"github.com/nadimtuhin/wa/internal/lock"
	"github.com/nadimtuhin/wa/internal/whatsapp"
)

const usage = `wa: read and send WhatsApp messages through the WhatsApp desktop app

  wa list [name] [--limit 20] [--unread] [--json]
  wa read <chat> [--limit 20] [--json]
  wa send <chat> <message> [--dry-run]
  wa lock on|off|status

<chat> is the exact name, a phone number with country code, or a JID from "wa list --json".
list and read never open WhatsApp, so nothing is marked as read.
Put -- before a message that starts with --.
wa asks for Touch ID or your Mac password: once per 5 minutes for list, read and
--dry-run, and every time for send. "wa lock off" stops this.
Leave the WhatsApp window alone while a send runs (about 3 seconds).
Exit codes: 0 done, 1 failed and nothing was sent, 2 may have been sent, so check before resending.`

// macOS app APIs only work on the thread the process started on.
func init() { runtime.LockOSThread() }

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "wa:", whatsapp.SafeForTerminal(err.Error()))
		os.Exit(exitCode(err))
	}
}

func exitCode(err error) int {
	var uncertain desktop.UncertainError
	if errors.As(err, &uncertain) {
		return 2
	}
	return 1
}

func run(arguments []string) error {
	if len(arguments) == 0 {
		fmt.Println(usage)
		return nil
	}
	if arguments[0] == "lock" {
		return runLock(arguments[1:])
	}
	commands := map[string]command{"list": runList, "read": runRead, "send": runSend}
	chosen, isKnown := commands[arguments[0]]
	if !isKnown {
		if arguments[0] == "help" || arguments[0] == "--help" || arguments[0] == "-h" {
			fmt.Println(usage)
			return nil
		}
		return fmt.Errorf("unknown command %q\n\n%s", arguments[0], usage)
	}
	parsed, err := parseOptions(arguments[1:])
	if err != nil {
		return err
	}
	guard, err := lock.Open()
	if err != nil {
		return err
	}
	return runGuarded(guard, arguments[0], parsed, chosen, openStore)
}

type command func(options, *whatsapp.Store) error

// runGuarded asks before opening the store, so that even "did you mean" suggestions stay private.
func runGuarded(g guard, name string, parsed options, chosen command, open func() (*whatsapp.Store, error)) error {
	if err := authorize(g, name, parsed); err != nil {
		return err
	}
	store, err := open()
	if err != nil {
		return err
	}
	return chosen(parsed, store)
}

func openStore() (*whatsapp.Store, error) {
	folder, err := whatsapp.DefaultFolder()
	if err != nil {
		return nil, err
	}
	return whatsapp.OpenStore(folder)
}

type guard interface {
	AllowRead() error
	AllowSend(reason string) error
}

func authorize(g guard, command string, parsed options) error {
	if command == "send" && !parsed.dryRun && len(parsed.words) == 2 {
		return g.AllowSend(sendReason(parsed.words[0], parsed.words[1]))
	}
	return g.AllowRead()
}

// sendReason completes the prompt's sentence: "wa" is trying to ...
// The recipient comes first, so that no message text can pose as it.
func sendReason(chat, message string) string {
	return fmt.Sprintf("message %s: “%s”", shorten(chat, 60), shorten(message, 80))
}

func shorten(text string, limit int) string {
	letters := []rune(strings.Join(strings.Fields(whatsapp.SafeForTerminal(whatsapp.Clean(text))), " "))
	if len(letters) <= limit {
		return string(letters)
	}
	return string(letters[:limit]) + "…"
}

func runLock(arguments []string) error {
	guard, err := lock.Open()
	if err != nil {
		return err
	}
	action := strings.Join(arguments, " ")
	switch action {
	case "on":
		err = guard.TurnOn()
	case "off":
		err = guard.TurnOff()
	case "status":
	default:
		return errors.New("usage: wa lock on|off|status")
	}
	if err != nil {
		return err
	}
	isOn, err := guard.IsOn()
	if err != nil {
		return err
	}
	if isOn {
		fmt.Println("The lock is on.")
	} else {
		fmt.Println("The lock is off.")
	}
	return nil
}

type options struct {
	words      []string
	limit      int
	unreadOnly bool
	asJSON     bool
	dryRun     bool
}

func parseOptions(arguments []string) (options, error) {
	parsed := options{limit: 20}
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		switch {
		case argument == "--json":
			parsed.asJSON = true
		case argument == "--unread":
			parsed.unreadOnly = true
		case argument == "--dry-run":
			parsed.dryRun = true
		case argument == "--limit":
			index++
			if index == len(arguments) {
				return parsed, errors.New("--limit needs a number above 0")
			}
			limit, err := strconv.Atoi(arguments[index])
			if err != nil || limit < 1 {
				return parsed, errors.New("--limit needs a number above 0")
			}
			parsed.limit = limit
		case argument == "--":
			parsed.words = append(parsed.words, arguments[index+1:]...)
			return parsed, nil
		case strings.HasPrefix(argument, "--"):
			return parsed, fmt.Errorf("unknown option %s\n\n%s", argument, usage)
		default:
			parsed.words = append(parsed.words, argument)
		}
	}
	return parsed, nil
}

func runList(parsed options, store *whatsapp.Store) error {
	chats, err := store.Chats()
	if err != nil {
		return err
	}
	namePart := strings.Join(parsed.words, " ")
	shown := []whatsapp.Chat{}
	for _, chat := range chats {
		isWanted := whatsapp.NameContains(chat, namePart) && (!parsed.unreadOnly || chat.Unread != 0)
		if isWanted && len(shown) < parsed.limit {
			shown = append(shown, chat)
		}
	}
	if parsed.asJSON {
		return printJSON(shown)
	}
	for _, chat := range shown {
		fmt.Println(whatsapp.SafeForTerminal(chatLine(chat)))
	}
	return nil
}

func chatLine(chat whatsapp.Chat) string {
	lastMessageAt := "no messages     "
	if chat.LastMessageAt != nil {
		lastMessageAt = shortDate(*chat.LastMessageAt)
	}
	kind := "chat "
	if chat.IsGroup {
		kind = "group"
	}
	line := lastMessageAt + "  " + kind + "  " + whatsapp.OneLine(chat.Name)
	if chat.IsArchived {
		line += "  [archived]"
	}
	if chat.Unread > 0 {
		return line + fmt.Sprintf("  (%d unread)", chat.Unread)
	}
	if chat.Unread < 0 {
		return line + "  (marked unread)"
	}
	return line
}

func runRead(parsed options, store *whatsapp.Store) error {
	if len(parsed.words) != 1 {
		return errors.New("usage: wa read <chat>. Quote names that contain spaces")
	}
	chat, err := findChat(parsed.words[0], store)
	if err != nil {
		return err
	}
	messages, err := store.Messages(chat, parsed.limit)
	if err != nil {
		return err
	}
	if parsed.asJSON {
		return printJSON(messages)
	}
	for _, message := range messages {
		fmt.Println(whatsapp.SafeForTerminal(messageLine(message)))
	}
	return nil
}

// messageLine indents later lines, so a message cannot pose as another one.
func messageLine(message whatsapp.Message) string {
	text := strings.ReplaceAll(message.Text, "\n", "\n    ")
	return fmt.Sprintf("%s  %s: %s", shortDate(message.SentAt), whatsapp.OneLine(message.Sender), text)
}

func runSend(parsed options, store *whatsapp.Store) error {
	if len(parsed.words) != 2 {
		return errors.New("usage: wa send <chat> <message>. Quote names and messages that contain spaces")
	}
	text := strings.TrimSpace(strings.ReplaceAll(parsed.words[1], "\r\n", "\n"))
	if text == "" {
		return errors.New("the message is empty")
	}
	if !utf8.ValidString(text) {
		return errors.New("the message is not valid UTF-8 text")
	}
	chat, err := findChat(parsed.words[0], store)
	if err != nil {
		return err
	}
	target := whatsapp.SafeForTerminal(fmt.Sprintf("%s (%s)", chat.Name, chat.JID))
	if parsed.dryRun {
		fmt.Printf("Would send to %s:\n%s\n", target, text)
		return nil
	}

	reachedServer, err := desktop.Send(text, chat, store)
	if err != nil {
		return err
	}
	if !reachedServer {
		fmt.Printf("Queued for %s: WhatsApp has it but has not delivered it to the server yet. Do not resend.\n", target)
		return nil
	}
	fmt.Println("Sent to", target)
	return nil
}

func findChat(query string, store *whatsapp.Store) (whatsapp.Chat, error) {
	chats, err := store.Chats()
	if err != nil {
		return whatsapp.Chat{}, err
	}
	return whatsapp.FindChat(query, chats)
}

func shortDate(date time.Time) string { return date.Local().Format("2006-01-02 15:04") }

func printJSON(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}
