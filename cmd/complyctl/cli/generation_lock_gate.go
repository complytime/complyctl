// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"fmt"
)

// acquireGenerationProcessGate serializes operations that use process-scoped locks.
func acquireGenerationProcessGate(ctx context.Context, gate chan struct{}) (func(), error) {
	select {
	case gate <- struct{}{}:
		return func() { <-gate }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("waiting for process generation lock: %w", ctx.Err())
	}
}
