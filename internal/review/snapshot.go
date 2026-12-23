package review

import (
	"compress/gzip"
	"errors"
	"io"
	"os"
	"strings"

	"redline/internal/bigfile"
)

func (r *Review) See(text string) {
	r.Seen, r.unsavedSnapshot = Hash(text), &text
}

func (r *Review) SeenText() (string, error) {
	if r.unsavedSnapshot != nil {
		return *r.unsavedSnapshot, nil
	}
	return readSnapshot(snapshotFile(r.Path, r.Seen))
}

func snapshotFile(doc, contentHash string) string {
	return strings.TrimSuffix(File(doc), ".json") + "." + contentHash + ".gz"
}

func readSnapshot(file string) (text string, err error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	unzip, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	return bigfile.Keep(unzip, StateDir())
}

type inSmallPieces struct{ io.Reader }

func writeSnapshot(file, text string) error {
	unfinished := file + ".tmp"
	f, err := os.OpenFile(unfinished, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	zip, err := gzip.NewWriterLevel(f, gzip.BestSpeed)
	if err != nil {
		return errors.Join(err, f.Close())
	}
	_, err = io.Copy(zip, inSmallPieces{strings.NewReader(text)})
	if err := errors.Join(err, zip.Close(), f.Close()); err != nil {
		return err
	}
	return os.Rename(unfinished, file)
}

func (r *Review) adoptOldSnapshot() {
	if r.OldSnapshot != nil {
		r.See(*r.OldSnapshot)
		r.OldSnapshot = nil
	}
}
