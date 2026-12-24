package lock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// person stands in for whoever answers the Touch ID prompt.
type person struct {
	refuses bool
	asked   int
	clock   time.Time
}

func (p *person) lock(t *testing.T) Lock {
	t.Helper()
	p.clock = time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	return Lock{
		folder: filepath.Join(t.TempDir(), "wa"),
		now:    func() time.Time { return p.clock },
		ask: func(string) error {
			p.asked++
			if p.refuses {
				return errors.New("refused")
			}
			return nil
		},
	}
}

func fresh(t *testing.T) (*person, Lock) {
	t.Helper()
	owner := &person{}
	return owner, owner.lock(t)
}

func TestTheLockIsOnByDefault(t *testing.T) {
	owner, l := fresh(t)
	owner.refuses = true

	if isOn, err := l.IsOn(); !isOn || err != nil {
		t.Errorf("isOn = %v, err = %v", isOn, err)
	}
	if l.AllowRead() == nil || l.AllowSend("send") == nil {
		t.Error("a new install was open without approval")
	}
}

func TestNobodyIsAskedOnceTheLockIsOff(t *testing.T) {
	owner, l := fresh(t)
	if err := l.TurnOff(); err != nil {
		t.Fatal(err)
	}
	owner.asked = 0

	if err := errors.Join(l.AllowRead(), l.AllowSend("send")); err != nil || owner.asked != 0 {
		t.Errorf("err = %v, asked %d times", err, owner.asked)
	}
}

func TestUnreadableSettingsKeepItLocked(t *testing.T) {
	_, l := fresh(t)
	if err := os.WriteFile(l.folder, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if l.AllowRead() == nil || l.AllowSend("send") == nil {
		t.Error("wa opened although its settings could not be read")
	}
}

func TestOneApprovalOpensReadingForFiveMinutes(t *testing.T) {
	owner, l := fresh(t)

	steps := []struct {
		wait      time.Duration
		wantAsked int
	}{{0, 1}, {4 * time.Minute, 1}, {time.Minute, 2}}
	for _, step := range steps {
		owner.clock = owner.clock.Add(step.wait)
		if err := l.AllowRead(); err != nil {
			t.Fatal(err)
		}
		if owner.asked != step.wantAsked {
			t.Errorf("after %v more: asked %d times, want %d", step.wait, owner.asked, step.wantAsked)
		}
	}
}

func TestAnApprovalFromTheFutureDoesNotCount(t *testing.T) {
	owner, l := fresh(t)
	l.AllowRead()
	owner.clock = owner.clock.Add(-time.Hour)

	l.AllowRead()

	if owner.asked != 2 {
		t.Errorf("asked %d times, want 2", owner.asked)
	}
}

func TestSendingAsksEveryTimeEvenWhileReadingIsOpen(t *testing.T) {
	owner, l := fresh(t)
	l.AllowRead()

	l.AllowSend("send")
	l.AllowSend("send")

	if owner.asked != 3 {
		t.Errorf("asked %d times, want 3", owner.asked)
	}
}

func TestSendingDoesNotOpenReading(t *testing.T) {
	owner, l := fresh(t)
	l.AllowSend("send")
	owner.refuses = true

	if err := l.AllowRead(); err == nil {
		t.Error("reading was allowed after approving only a send")
	}
}

func TestRefusalBlocksEverythingAndKeepsTheLockOn(t *testing.T) {
	owner, l := fresh(t)
	owner.refuses = true

	for name, err := range map[string]error{
		"read": l.AllowRead(), "read again": l.AllowRead(), "send": l.AllowSend("send"), "turn off": l.TurnOff(),
	} {
		if err == nil {
			t.Errorf("%s was allowed", name)
		}
	}
	if isOn, _ := l.IsOn(); !isOn {
		t.Error("the lock came off without approval")
	}
}

func TestTurningOnClosesAnEarlierApproval(t *testing.T) {
	owner, l := fresh(t)
	l.AllowRead()
	l.TurnOff()
	l.TurnOn()
	owner.refuses = true

	if err := l.AllowRead(); err == nil {
		t.Error("an approval from before the lock was turned on still counts")
	}
}
