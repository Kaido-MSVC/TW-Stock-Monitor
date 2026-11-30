package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

func listenLoopback(port string) (net.Listener, error) {
	cfg := net.ListenConfig{Control: func(_, _ string, socket syscall.RawConn) error {
		var sockErr error
		err := socket.Control(func(fd uintptr) {
			// Winsock defines SO_EXCLUSIVEADDRUSE as the bitwise inverse of SO_REUSEADDR.
			sockErr = windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, ^windows.SO_REUSEADDR, 1)
		})
		if err != nil {
			return err
		}
		return sockErr
	}}
	return cfg.Listen(context.Background(), "tcp4", net.JoinHostPort("127.0.0.1", port))
}

func lockDirectory(dir string) (*os.File, error) {
	lock, err := os.OpenFile(filepath.Join(dir, "instance.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	err = windows.LockFileEx(windows.Handle(lock.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if err != nil {
		lock.Close()
		return nil, err
	}
	return lock, nil
}

func openBrowser(address string) error {
	open, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	url, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, open, url, nil, nil, windows.SW_SHOWNORMAL)
}
