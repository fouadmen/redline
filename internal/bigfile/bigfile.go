// Package bigfile gives access to large files without holding them in memory.
package bigfile

import (
	"errors"
	"io"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

const Large = 1 << 20

func Read(path, scratchFolder string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.Size() < Large {
		source, err := os.ReadFile(path)
		return string(source), err
	}
	return mapPrivateCopy(scratchFolder, func(copyPath string) error {
		if clone(path, copyPath) == nil {
			return nil
		}
		original, err := os.Open(path)
		if err != nil {
			return err
		}
		return errors.Join(writeFile(copyPath, original), original.Close())
	})
}

func Keep(source io.Reader, scratchFolder string) (string, error) {
	return mapPrivateCopy(scratchFolder, func(copyPath string) error { return writeFile(copyPath, source) })
}

func writeFile(path string, source io.Reader) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, source)
	return errors.Join(err, f.Close())
}

func mapPrivateCopy(scratchFolder string, makeCopy func(path string) error) (text string, err error) {
	if err := os.MkdirAll(scratchFolder, 0o700); err != nil {
		return "", err
	}
	folder, err := os.MkdirTemp(scratchFolder, "open-*")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()
	path := folder + "/copy"
	if err := makeCopy(path); err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return "", err
	}
	mapped, err := unix.Mmap(int(f.Fd()), 0, int(info.Size()), unix.PROT_READ, unix.MAP_PRIVATE)
	if err != nil {
		return "", err
	}
	return unsafe.String(unsafe.SliceData(mapped), len(mapped)), nil
}
