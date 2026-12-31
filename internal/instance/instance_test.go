package instance

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func takeLock(t *testing.T, root string) *Instance {
	t.Helper()
	owner, err := Acquire(root, "background")
	if err != nil || owner == nil {
		t.Fatalf("expected primary launch, got %v, %v", owner, err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	return owner
}

func launchAgain(t *testing.T, root, action string) {
	t.Helper()
	other, err := Acquire(root, action)
	if other != nil {
		other.Close()
		t.Fatalf("unexpected second owner for %q", action)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestForwardAndRestart(t *testing.T) {
	for _, name := range []string{"regular", "long"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if name == "long" {
				root = filepath.Join(root, strings.Repeat("时", 50))
				if err := os.Mkdir(root, 0700); err != nil {
					t.Fatal(err)
				}
			}
			owner := takeLock(t, root)
			launchAgain(t, root, "background")
			for _, action := range []string{"show", "add", "widget"} {
				launchAgain(t, root, action)
				select {
				case got := <-owner.Requests():
					if got != action {
						t.Fatalf("received %q, want %q", got, action)
					}
				case <-time.After(2 * time.Second):
					t.Fatalf("missing %q", action)
				}
			}
			if err := owner.Close(); err != nil {
				t.Fatal(err)
			}
			if _, ok := <-owner.Requests(); ok {
				t.Fatal("request channel still open")
			}
			takeLock(t, root)
		})
	}
}

func TestOwnerStarting(t *testing.T) {
	root := t.TempDir()
	lock, err := os.Create(filepath.Join(root, ".lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	// Background launches need no listener, even during startup.
	launchAgain(t, root, "background")
	result := make(chan error, 1)
	go func() {
		_, err := Acquire(root, "add")
		result <- err
	}()
	time.Sleep(150 * time.Millisecond)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(root, "instance.sock"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	_ = listener.SetDeadline(time.Now().Add(time.Second))
	c, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	got, err := io.ReadAll(c)
	if err != nil || string(got) != "add" {
		t.Fatalf("startup request %q, %v", got, err)
	}
}

func TestCloseBusyOwner(t *testing.T) {
	for _, name := range []string{"full", "idle"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			owner := takeLock(t, root)
			switch name {
			case "full":
				for i := 0; i <= cap(owner.Requests()); i++ {
					launchAgain(t, root, "show")
				}
			case "idle":
				c, err := net.Dial("unix", filepath.Join(root, "instance.sock"))
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
			}
			done := make(chan error, 1)
			go func() { done <- owner.Close() }()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("Close blocked")
			}
			takeLock(t, root)
		})
	}
}
