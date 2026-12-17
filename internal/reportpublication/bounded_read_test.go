// SPDX-License-Identifier: Apache-2.0

package reportpublication

import (
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadBounded_ExactAndExceededLimits(t *testing.T) {
	tests := []struct {
		name  string
		input string
		limit int64
		fail  bool
	}{
		{"empty at zero", "", 0, false},
		{"nonempty at zero", "a", 0, true},
		{"below limit", "ab", 3, false},
		{"exact limit", "abc", 3, false},
		{"over limit", "abcd", 3, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := ReadBounded(strings.NewReader(tt.input), tt.limit)
			if tt.fail {
				require.ErrorContains(t, err, "byte limit exceeded")
				assert.Nil(t, data)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.input, string(data))
		})
	}
}

func TestReadBounded_ConsumptionStopsAfterOneExtraByte(t *testing.T) {
	const limit = 3
	reader := &io.LimitedReader{R: strings.NewReader("abcdefghij"), N: 10}
	data, err := ReadBounded(reader, limit)
	require.ErrorContains(t, err, "byte limit exceeded (3 bytes)")
	assert.Nil(t, data)
	assert.Equal(t, int64(6), reader.N, "consume only the bound plus one byte")
}

func TestReadBounded_ReadFailureDiscardsPartialData(t *testing.T) {
	cause := errors.New("reader failed")
	reader := io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(cause))
	data, err := ReadBounded(reader, 100)
	require.ErrorIs(t, err, cause)
	assert.Nil(t, data)
}

func TestReadBounded_InvalidLimitDoesNotRead(t *testing.T) {
	for _, limit := range []int64{-1, math.MaxInt64} {
		reader := &io.LimitedReader{R: strings.NewReader("data"), N: 4}
		data, err := ReadBounded(reader, limit)
		require.ErrorContains(t, err, "invalid byte limit")
		assert.Nil(t, data)
		assert.Equal(t, int64(4), reader.N)
	}
}
