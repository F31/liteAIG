package main

import (
	"net"
	"strings"
	"testing"
)

func TestListenFirstAvailableSkipsBusyPort(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = occupied.Close() }()
	busyAddr := occupied.Addr().String()
	busyPort := occupied.Addr().(*net.TCPAddr).Port

	listener, actual, err := listenFirstAvailable(busyAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	if actual == busyAddr {
		t.Fatalf("listenFirstAvailable returned occupied address %q", actual)
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	if actualPort == busyPort {
		t.Fatalf("actual port %d equals occupied port %d", actualPort, busyPort)
	}
	if !strings.HasPrefix(actual, "127.0.0.1:") {
		t.Fatalf("actual address = %q, want loopback host preserved", actual)
	}
}

func TestListenFirstAvailablePortZero(t *testing.T) {
	listener, actual, err := listenFirstAvailable("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	if strings.HasSuffix(actual, ":0") || actual != listener.Addr().String() {
		t.Fatalf("actual address = %q, listener = %q", actual, listener.Addr().String())
	}
}

func TestRunAutoPortsReportsActualAddress(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = occupied.Close() }()
	busyAddr := occupied.Addr().String()
	closed := make(chan struct{})
	close(closed)
	var stdout, stderr strings.Builder
	code := run([]string{"--auto-ports", "--ready-addr", busyAddr, "--admin-addr", "127.0.0.1:0", "--gateway-addr", "127.0.0.1:0"}, &stdout, &stderr, closed)
	if code != 0 {
		t.Fatalf("run code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "ready-addr=") || strings.Contains(stdout.String(), "ready-addr="+busyAddr) {
		t.Fatalf("auto-ports did not report a replacement address: %s", stdout.String())
	}
	if strings.Contains(stderr.String(), "address already in use") {
		t.Fatalf("unexpected bind error: %s", stderr.String())
	}
}
