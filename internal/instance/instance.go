// Package instance coordinates desktop launches that share the same data directory.
package instance

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// Instance owns the data directory lock and the local launch-request socket.
type Instance struct {
	requests <-chan string
	close    func() error
}

// Acquire takes the lock in an existing data directory. A second launch
// forwards its action to the owner and returns (nil, nil) on success.
func Acquire(root, action string) (owner *Instance, err error) {
	lock, err := os.OpenFile(filepath.Join(root, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	defer func() {
		if owner == nil {
			lock.Close()
		}
	}()

	socket := filepath.Join(root, "instance.sock")
	if len(socket) >= 105 {
		// Long XDG paths can exceed sockaddr_un. All launches use the same
		// Linux abstract socket for this user and lock file.
		info, err := lock.Stat()
		if err != nil {
			return nil, err
		}
		socket = fmt.Sprintf("@shiji-%d-%d", os.Getuid(), info.Sys().(*syscall.Stat_t).Ino)
	}

	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, err
		}
		if action == "background" {
			return nil, nil
		}
		return nil, forward(socket, action)
	}

	// Only the lock owner may clean up a socket left behind after a crash.
	if socket[0] != '@' {
		if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return nil, err
	}

	requests := make(chan string, 16)
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer close(done)
		defer close(requests)
		serve(ctx, listener, requests)
	}()
	return &Instance{
		requests: requests,
		close: sync.OnceValue(func() error {
			cancel()
			err := listener.Close()
			<-done
			return errors.Join(err, lock.Close())
		}),
	}, nil
}

// Requests delivers actions for the GTK event loop and closes on shutdown.
func (i *Instance) Requests() <-chan string { return i.requests }

// Close stops accepting requests before releasing the data directory lock.
func (i *Instance) Close() error { return i.close() }

func forward(socket, action string) error {
	// The owner may still be starting its listener after obtaining the lock.
	for attempt := 0; attempt < 12; attempt++ {
		c, err := net.DialTimeout("unix", socket, 300*time.Millisecond)
		if err == nil {
			defer c.Close()
			_, err = io.WriteString(c, action)
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("时记已在运行，请从托盘打开")
}

func serve(ctx context.Context, listener net.Listener, requests chan<- string) {
	for {
		c, err := listener.Accept()
		if err != nil {
			return
		}
		// Closing the listener alone cannot unblock an already accepted peer.
		stop := context.AfterFunc(ctx, func() { c.Close() })
		_ = c.SetReadDeadline(time.Now().Add(time.Second))
		data, err := io.ReadAll(io.LimitReader(c, 32))
		stop()
		c.Close()
		if err != nil {
			continue
		}
		switch action := string(data); action {
		case "widget", "show", "add":
			select {
			case requests <- action:
			case <-ctx.Done():
				return
			}
		}
	}
}
