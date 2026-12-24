package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/nadimtuhin/wa/internal/desktop"
	"github.com/nadimtuhin/wa/internal/whatsapp"
)

func TestExitCodeSeparatesNotSentFromUncertain(t *testing.T) {
	if got := exitCode(errors.New("not sent")); got != 1 {
		t.Errorf("not sent = %d", got)
	}
	if got := exitCode(fmt.Errorf("wrapped: %w", desktop.UncertainError{})); got != 2 {
		t.Errorf("uncertain = %d", got)
	}
}

func TestAMessageCannotPoseAsAnotherLine(t *testing.T) {
	line := messageLine(whatsapp.Message{Sender: "Ra\nhim", Text: "hi\n2026-01-01 10:00  Me: yes"})

	lines := strings.Split(line, "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[1], "    ") {
		t.Errorf("got %q", line)
	}
}

func TestParseOptions(t *testing.T) {
	parsed, err := parseOptions([]string{"Rahim", "--dry-run", "--", "--hi"})
	if err != nil || !parsed.dryRun || strings.Join(parsed.words, "|") != "Rahim|--hi" {
		t.Errorf("got %+v, %v", parsed, err)
	}
	for _, bad := range [][]string{{"--limit"}, {"--limit", "0"}, {"--nope"}} {
		if _, err := parseOptions(bad); err == nil {
			t.Errorf("parseOptions(%q) should fail", bad)
		}
	}
}

type fakeGuard struct {
	calls   []string
	refusal error
}

func (g *fakeGuard) AllowRead() error {
	g.calls = append(g.calls, "read")
	return g.refusal
}
func (g *fakeGuard) AllowSend(reason string) error {
	g.calls = append(g.calls, reason)
	return g.refusal
}

func TestOnlyARealSendAsksForSending(t *testing.T) {
	cases := []struct {
		command string
		parsed  options
		want    string
	}{
		{"list", options{}, "read"},
		{"read", options{words: []string{"Rahim"}}, "read"},
		{"send", options{words: []string{"Rahim", "hi"}, dryRun: true}, "read"},
		{"send", options{words: []string{"Rahim", "hi\n\u2028  there"}}, "message Rahim: “hi there”"},
	}
	for _, c := range cases {
		g := &fakeGuard{}

		authorize(g, c.command, c.parsed)

		if got := strings.Join(g.calls, "|"); got != c.want {
			t.Errorf("%s %+v asked for %q, want %q", c.command, c.parsed, got, c.want)
		}
	}
}

func TestLongMessagesAreShortenedInThePrompt(t *testing.T) {
	if got := shorten(strings.Repeat("ক", 100), 80); got != strings.Repeat("ক", 80)+"…" {
		t.Errorf("got %q", got)
	}
}

func TestARefusalNeverOpensTheStore(t *testing.T) {
	refused := errors.New("refused")
	for _, name := range []string{"list", "read", "send"} {
		for _, refusal := range []error{refused, nil} {
			wasOpened, hasRun := false, false
			open := func() (*whatsapp.Store, error) { wasOpened = true; return nil, nil }
			chosen := func(options, *whatsapp.Store) error { hasRun = true; return nil }
			parsed := options{words: []string{"Rahim", "hi"}}

			err := runGuarded(&fakeGuard{refusal: refusal}, name, parsed, chosen, open)

			isAllowed := refusal == nil
			if !errors.Is(err, refusal) || wasOpened != isAllowed || hasRun != isAllowed {
				t.Errorf("%s, refusal %v: err %v, opened %v, ran %v", name, refusal, err, wasOpened, hasRun)
			}
		}
	}
}
