// SPDX-License-Identifier: Apache-2.0

//go:build !aix

package cli

import "context"

func acquireLocalGenerationLock(context.Context) (func(), error) {
	return func() {}, nil
}
