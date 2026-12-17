// SPDX-License-Identifier: Apache-2.0

package reportpublication

import (
	"fmt"
	"io"
	"math"
)

// ReadBounded reads at most maxBytes+1 bytes and returns complete input only.
// The caller selects the report or manifest limit and owns reader confinement
// and closure. Negative limits and math.MaxInt64 are rejected. Any read or size
// error returns nil data; underlying read errors remain available via errors.Is.
func ReadBounded(reader io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes < 0 || maxBytes == math.MaxInt64 {
		return nil, fmt.Errorf("invalid byte limit %d", maxBytes)
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read bounded input: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("byte limit exceeded (%d bytes)", maxBytes)
	}
	return data, nil
}
