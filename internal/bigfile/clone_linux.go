package bigfile

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func clone(from, to string) (err error) {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	target, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	cloned := unix.IoctlFileClone(int(target.Fd()), int(source.Fd()))
	if err := target.Close(); err != nil {
		return err
	}
	if cloned != nil {
		return errors.Join(cloned, os.Remove(to))
	}
	return nil
}
