// SPDX-License-Identifier: Apache-2.0

//go:build !linux && !darwin

package cli

import "io"

func writeCleanupString(out io.Writer, text string) (int, error) {
	return io.WriteString(out, text)
}
