package tui

import "syscall"

func wait(fd int, set *syscall.FdSet) (bool, error) {
	err := syscall.Select(fd+1, set, nil, nil, &syscall.Timeval{Usec: 100_000})
	return err == nil && set.Bits[fd/32]&(1<<(fd%32)) != 0, err
}
