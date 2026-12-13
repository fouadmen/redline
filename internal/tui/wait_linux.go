package tui

import "syscall"

func wait(fd int, set *syscall.FdSet) (bool, error) {
	n, err := syscall.Select(fd+1, set, nil, nil, &syscall.Timeval{Usec: 100_000})
	return n > 0, err
}
