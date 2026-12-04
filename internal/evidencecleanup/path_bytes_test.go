// SPDX-License-Identifier: Apache-2.0

package evidencecleanup

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFinalizeOutcome_AllPathOccurrences(t *testing.T) {
	path := "raw/~\xfb\xff"
	reason := Reason{Code: CodeSafety, Message: path, Paths: []string{path}}
	detail := &OutcomeError{Code: CodeSafety, Message: path, Paths: []string{path},
		RecoverySteps: []string{path}, Causes: []*OutcomeError{{Paths: []string{path},
			Causes: []*OutcomeError{{Paths: []string{path}}}}}}
	outcome := NewOutcome(nil)
	outcome.Workspace = &path
	outcome.RemovedPaths = []string{path}
	outcome.Error = detail
	outcome.Groups = []OutcomeGroup{{ID: path, Reasons: []Reason{reason}, Error: detail,
		RemovedPaths: []string{path}, Members: []OutcomeMember{{Path: path,
			Reasons: []Reason{reason}, Error: detail, RemovedPaths: []string{path}}}},
		{ID: "opaque\xff", Members: []OutcomeMember{{Path: "valid"}}}}
	outcome.Exclusions = []OutcomeExclusion{{Path: path, Reasons: []Reason{reason}}}
	outcome.PathBytes = map[string]string{"/stale": "must disappear"}
	final := FinalizeOutcome(outcome)
	want := map[string]string{}
	for _, pointer := range []string{
		"/workspace", "/removed_paths/0", "/error/paths/0",
		"/error/causes/0/paths/0", "/error/causes/0/causes/0/paths/0",
		"/groups/0/id", "/groups/0/reasons/0/paths/0", "/groups/0/removed_paths/0",
		"/groups/0/error/paths/0", "/groups/0/error/causes/0/paths/0",
		"/groups/0/error/causes/0/causes/0/paths/0", "/groups/0/members/0/path",
		"/groups/0/members/0/reasons/0/paths/0", "/groups/0/members/0/removed_paths/0",
		"/groups/0/members/0/error/paths/0", "/groups/0/members/0/error/causes/0/paths/0",
		"/groups/0/members/0/error/causes/0/causes/0/paths/0",
		"/exclusions/0/path", "/exclusions/0/reasons/0/paths/0",
	} {
		want[pointer] = path
	}
	assertPathByteWire(t, final, want)
	assert.Equal(t, path, final.Groups[0].Members[0].Path, "raw paths must not be rewritten")
	assert.Equal(t, path, final.Error.Message, "messages are not path metadata")
	assert.Equal(t, map[string]string{"/stale": "must disappear"}, outcome.PathBytes,
		"finalization must not mutate the previous envelope's metadata")
	data, err := json.Marshal(final)
	require.NoError(t, err)
	again, err := json.Marshal(FinalizeOutcome(final))
	require.NoError(t, err)
	assert.Equal(t, data, again, "metadata encoding must be deterministic")
	// encoding/json sorts map keys; verify the actual encoded metadata as well.
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &fields))
	previous := ""
	decoder := json.NewDecoder(strings.NewReader(string(fields["path_bytes"])))
	_, err = decoder.Token()
	require.NoError(t, err)
	for decoder.More() {
		key, err := decoder.Token()
		require.NoError(t, err)
		require.IsType(t, "", key)
		assert.Greater(t, key.(string), previous)
		previous = key.(string)
		var value string
		require.NoError(t, decoder.Decode(&value))
	}
}

func TestFinalizeOutcome_EmptyAndValidUTF8(t *testing.T) {
	for _, path := range []string{"", "plain", "日本語/~", "literal\ufffd"} {
		t.Run(path, func(t *testing.T) {
			outcome := NewOutcome(nil)
			outcome.Workspace = &path
			outcome.RemovedPaths = []string{path}
			final := FinalizeOutcome(outcome)
			assertPathByteWire(t, final, map[string]string{})
			assert.Equal(t, path, *final.Workspace)
			assert.Equal(t, []string{path}, final.RemovedPaths)
		})
	}
	assertPathByteWire(t, NewOutcome(nil), map[string]string{})
	assertPathByteWire(t, FinalizeOutcome(Outcome{}), map[string]string{})
}

func TestPointerChild_RFC6901Escapes(t *testing.T) {
	assert.Equal(t, "/a~1b~0c/~01~1", pointerChild(pointerChild("", "a/b~c"), "~1/"))
	doc := map[string]any{"a/b~c": map[string]any{"~1/": "value"}}
	assert.Equal(t, "value", resolvePathBytePointer(t, doc, "/a~1b~0c/~01~1"))
	assert.Equal(t, "/", pointerChild("", ""))
}

func TestFinalizeOutcome_FinalArrayIndexesAndRefresh(t *testing.T) {
	outcome := NewOutcome(nil)
	outcome.Groups = []OutcomeGroup{{ID: "valid", Members: make([]OutcomeMember, 11)}}
	outcome.Groups[0].Members[0].Path = "valid"
	outcome.Groups[0].Members[10].Path = "late/\xff"
	first := FinalizeOutcome(outcome)
	assertPathByteWire(t, first, map[string]string{"/groups/0/members/10/path": "late/\xff"})
	workspace := "/late-workspace/\xfe"
	outcome.Workspace = &workspace
	outcome.Groups[0].Members = nil
	outcome.Error = &OutcomeError{Paths: []string{"late-error/\xff"}}
	final := FinalizeOutcome(outcome)
	assertPathByteWire(t, final, map[string]string{
		"/workspace": workspace, "/error/paths/0": "late-error/\xff"})
	assert.NotContains(t, final.PathBytes, "/groups/0/id", "an opaque ID is not a known path")
}

// Decode only generic JSON values: production types/tags must not define both
// the encoder and the test oracle for path occurrence locations.
func assertPathByteWire(t *testing.T, outcome Outcome, want map[string]string) {
	t.Helper()
	data, err := json.Marshal(outcome)
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(data, &doc))
	metadata, ok := doc["path_bytes"].(map[string]any)
	require.True(t, ok, "path_bytes must be an object, not absent/null")
	require.Len(t, metadata, len(want))
	for pointer, path := range want {
		encoded, ok := metadata[pointer].(string)
		require.True(t, ok, pointer)
		original, err := base64.StdEncoding.Strict().DecodeString(encoded)
		require.NoError(t, err, pointer)
		assert.Equal(t, []byte(path), original, pointer)
		assert.Equal(t, base64.StdEncoding.EncodeToString([]byte(path)), encoded)
		assert.Equal(t, string([]rune(path)),
			resolvePathBytePointer(t, doc, pointer), pointer)
	}
}

func resolvePathBytePointer(t *testing.T, value any, pointer string) any {
	t.Helper()
	require.True(t, strings.HasPrefix(pointer, "/"))
	for _, token := range strings.Split(pointer[1:], "/") {
		token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
		switch container := value.(type) {
		case map[string]any:
			var exists bool
			value, exists = container[token]
			require.True(t, exists, pointer)
		case []any:
			index, err := strconv.Atoi(token)
			require.NoError(t, err)
			require.GreaterOrEqual(t, index, 0)
			require.Less(t, index, len(container))
			value = container[index]
		default:
			t.Fatalf("pointer %q traverses a non-container", pointer)
		}
	}
	return value
}
