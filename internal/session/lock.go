package session

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// held keeps the lock of the session for as long as the process lives; asking
// for it again is no second Telega.
var held *os.File

// lock lets one Telega at a time use the session in dir. Telegram takes the
// same authorization key coming from two connections at once for a stolen one
// and revokes it (AUTH_KEY_DUPLICATED): a second Telega started by mistake
// would cost the first its sign-in.
func lock(dir string) error {
	path := filepath.Join(dir, "lock")
	if held != nil && held.Name() == path {
		return nil
	}

	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}

	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = file.Close()

		if errors.Is(err, unix.EWOULDBLOCK) {
			return errors.New("telega is already running with this account; two at once would sign both out")
		}

		return err
	}

	held = file

	return nil
}
