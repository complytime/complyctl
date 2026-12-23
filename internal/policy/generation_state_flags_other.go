// SPDX-License-Identifier: Apache-2.0

//go:build !unix

package policy

import "os"

// Non-unix platforms read generation state with a plain O_RDONLY open.
// Unlike the unix O_NOFOLLOW|O_NONBLOCK path, a swapped-in FIFO between
// lstat and open could block at open before SameFile verification runs.
// Accepted residual risk under the local-attacker model (the workspace
// owner is trusted; see docs/EVIDENCE.md); unix platforms do not have
// this gap.
const generationStateReadFlags = os.O_RDONLY
