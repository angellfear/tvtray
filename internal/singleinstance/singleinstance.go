// Package singleinstance keeps one copy of the app running per instance id:
// the primary listens on a localhost port, and every later copy notifies it
// and exits. No OS-specific locks — a loopback TCP port works everywhere.
package singleinstance

import (
	"fmt"
	"hash/crc32"
	"log/slog"

	"net"
	"strconv"
	"time"
	"tvtray/internal/crash"
)

// Acquire makes this process the primary instance. If another copy is
// already running, it is notified and (false, nil) returns. On the primary,
// onNotify is called for every later launch; cleanup releases the port.
func Acquire(id string, onNotify func()) (ok bool, cleanup func()) {
	port := 43210 + int(crc32.ChecksumIEEE([]byte(id))%20000)
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	// A running primary? Tell it and leave.
	if c, err := net.DialTimeout("tcp", addr, 500*time.Millisecond); err == nil {
		fmt.Fprintln(c, "show")
		c.Close()
		return false, nil
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// Nobody answered but the port is taken anyway: exit quietly.
		return false, nil
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return // listener closed: shutting down
			}
			func() {
				defer crash.Guard(slog.Default(), "singleinstance accept")
				c.Close()
				if onNotify != nil {
					go onNotify()
				}
			}()
		}
	}()
	return true, func() { ln.Close() }
}
