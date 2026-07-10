package socket

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"time"

	"keyghost/internal/protocol"
)

type Server struct {
	Path string
}

func NewServer(path string) *Server {
	return &Server{Path: path}
}

func (s *Server) Listen() (net.Listener, error) {
	ln, err := net.Listen("unix", s.Path)
	if err == nil {
		return ln, nil
	}
	if err := removeStaleSocket(s.Path); err != nil {
		return nil, err
	}
	return net.Listen("unix", s.Path)
}

func ReadEvents(conn net.Conn, events chan<- protocol.Event, done chan<- error) {
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		var ev protocol.Event
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			done <- err
			return
		}
		events <- ev
	}
	if err := scanner.Err(); err != nil {
		done <- err
		return
	}
	done <- nil
}

func removeStaleSocket(path string) error {
	if path == "" {
		return errors.New("socket path is required")
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	conn, err := net.DialTimeout("unix", path, 100*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		return errors.New("socket already has an active listener")
	}
	return os.Remove(path)
}
