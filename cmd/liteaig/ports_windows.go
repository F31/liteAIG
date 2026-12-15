//go:build windows

package main

import "syscall"

const syscallAddrInUse = syscall.Errno(10048)
