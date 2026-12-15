package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
)

const maxAutoPortAttempts = 100

// listenFirstAvailable binds addr, or the next available port when the
// requested port is already in use. The returned address preserves the
// requested host form and reflects the port actually bound.
func listenFirstAvailable(addr string) (net.Listener, string, error) {
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, "", fmt.Errorf("invalid listen address %q: %w", addr, err)
	}
	start, err := strconv.Atoi(portText)
	if err != nil || start < 0 || start > 65535 {
		return nil, "", fmt.Errorf("invalid listen port in %q", addr)
	}
	if start == 0 {
		listener, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
		if err != nil {
			return nil, "", err
		}
		return listener, actualListenAddr(host, listener), nil
	}
	for offset := 0; offset < maxAutoPortAttempts && start+offset <= 65535; offset++ {
		port := start + offset
		candidate := net.JoinHostPort(host, strconv.Itoa(port))
		listener, err := net.Listen("tcp", candidate)
		if err == nil {
			return listener, candidate, nil
		}
		if !isPortInUse(err) {
			return nil, "", err
		}
	}
	return nil, "", fmt.Errorf("no free port found near %s", addr)
}

func actualListenAddr(host string, listener net.Listener) string {
	if tcp, ok := listener.Addr().(*net.TCPAddr); ok {
		return net.JoinHostPort(host, strconv.Itoa(tcp.Port))
	}
	return listener.Addr().String()
}

func isPortInUse(err error) bool {
	if errors.Is(err, syscallAddrInUse) {
		return true
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "address already in use") || strings.Contains(message, "only one usage") || strings.Contains(message, "already in use")
}

func serveHTTP(server *http.Server, listener net.Listener, stderr io.Writer) {
	var err error
	if listener != nil {
		err = server.Serve(listener)
	} else {
		err = server.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(stderr, err)
	}
}
