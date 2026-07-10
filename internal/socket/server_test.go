package socket

import (
	"net"
	"os"
	"testing"
)

func TestListenRemovesStaleSocketFile(t *testing.T) {
	path := "/tmp/keyghost-test-stale.sock"
	_ = os.Remove(path)
	defer os.Remove(path)
	if err := os.WriteFile(path, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	ln, err := NewServer(path).Listen()
	if err != nil {
		t.Fatalf("listen with stale socket: %v", err)
	}
	defer ln.Close()
}

func TestListenRejectsActiveSocket(t *testing.T) {
	path := "/tmp/keyghost-test-active.sock"
	_ = os.Remove(path)
	defer os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	if _, err := NewServer(path).Listen(); err == nil {
		t.Fatalf("expected active socket error")
	}
}
