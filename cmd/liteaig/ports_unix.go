//go:build !windows

package main

import "syscall"

const syscallAddrInUse = syscall.EADDRINUSE
