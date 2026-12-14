// SPDX-License-Identifier: Apache-2.0

//go:build unix

package policy

import (
	"os"

	"golang.org/x/sys/unix"
)

const generationStateReadFlags = os.O_RDONLY | unix.O_NONBLOCK | unix.O_NOFOLLOW
