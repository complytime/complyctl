// SPDX-License-Identifier: Apache-2.0

//go:build !unix

package policy

import "os"

const generationStateReadFlags = os.O_RDONLY
