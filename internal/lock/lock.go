// Package lock asks for Touch ID, or the Mac password, before wa is used.
// It guards the wa command only: other programs can still read WhatsApp's files.
package lock

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const (
	// ReadWindow is how long one approval keeps list and read open.
	ReadWindow = 5 * time.Minute

	disabledFile = "lock-disabled"
	approvedFile = "read-approved"
)

type Lock struct {
	folder string
	now    func() time.Time
	ask    func(reason string) error
}

func Open() (Lock, error) {
	settings, err := os.UserConfigDir()
	if err != nil {
		return Lock{}, err
	}
	return Lock{folder: filepath.Join(settings, "wa"), now: time.Now, ask: askForTouchID}, nil
}

// IsOn is true unless the owner turned the lock off, and also when that cannot be read.
func (l Lock) IsOn() (bool, error) {
	_, err := os.Stat(l.path(disabledFile))
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	return err != nil, err
}

// TurnOn also ends an earlier approval, so it locks reading at once.
func (l Lock) TurnOn() error {
	return errors.Join(l.remove(approvedFile), l.remove(disabledFile))
}

func (l Lock) TurnOff() error {
	isOn, err := l.IsOn()
	if err != nil || !isOn {
		return err
	}
	if err := l.ask("turn off its lock"); err != nil {
		return err
	}
	return l.write(disabledFile, "")
}

// AllowRead asks at most once per ReadWindow.
func (l Lock) AllowRead() error {
	isOn, err := l.IsOn()
	if err != nil || !isOn || l.wasJustApproved() {
		return err
	}
	if err := l.ask("read your WhatsApp messages"); err != nil {
		return err
	}
	return l.write(approvedFile, l.now().Format(time.RFC3339Nano))
}

// AllowSend asks every time.
func (l Lock) AllowSend(reason string) error {
	isOn, err := l.IsOn()
	if err != nil || !isOn {
		return err
	}
	return l.ask(reason)
}

func (l Lock) wasJustApproved() bool {
	content, err := os.ReadFile(l.path(approvedFile))
	if err != nil {
		return false
	}
	approvedAt, err := time.Parse(time.RFC3339Nano, string(content))
	if err != nil {
		return false
	}
	age := l.now().Sub(approvedAt)
	return age >= 0 && age < ReadWindow
}

func (l Lock) write(file, content string) error {
	if err := os.MkdirAll(l.folder, 0o700); err != nil {
		return err
	}
	return os.WriteFile(l.path(file), []byte(content), 0o600)
}

func (l Lock) remove(file string) error {
	err := os.Remove(l.path(file))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (l Lock) path(file string) string { return filepath.Join(l.folder, file) }
