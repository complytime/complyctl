// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cli

import (
	"io"
	"os"
	"os/signal"
	"syscall"
)

func writeCleanupString(out io.Writer, text string) (int, error) {
	// Go otherwise terminates on a broken stdout/stderr pipe before Write
	// returns. Keep irreversible cleanup progress reportable through the normal
	// EPIPE fallback. Scope Notify to this write; never globally ignore SIGPIPE
	// or change the behavior of other commands after cleanup returns.
	brokenPipe := make(chan os.Signal, 1)
	signal.Notify(brokenPipe, syscall.SIGPIPE)
	defer signal.Stop(brokenPipe)
	return io.WriteString(out, text)
}
