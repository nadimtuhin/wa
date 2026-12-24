package desktop

import (
	"os"
	"path/filepath"
	"syscall"
)

// waitForTurn lets one wa process use the WhatsApp window at a time; others queue here.
func waitForTurn() (release func(), err error) {
	cacheFolder, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cacheFolder, 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(cacheFolder, "wa-send.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		file.Close()
		return nil, err
	}
	return func() { file.Close() }, nil
}
