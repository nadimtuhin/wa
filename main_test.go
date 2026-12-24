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
