package bigfile

import "golang.org/x/sys/unix"

func clone(from, to string) error { return unix.Clonefile(from, to, 0) }
