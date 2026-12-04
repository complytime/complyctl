// SPDX-License-Identifier: Apache-2.0

package reportpublication

import (
	"encoding/json"
	"fmt"
	"strconv"
)

// The fixed schema rejects composite scalar fields immediately rather than
// traversing arbitrary input depth, remaining below discovery's nesting ceiling.
func validateObject(decoder *json.Decoder, report bool) error {
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return fmt.Errorf("publication object required")
	}
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("publication field: %w", err)
		}
		key, ok := token.(string)
		if !ok || seen[key] {
			return fmt.Errorf("duplicate publication field %q", key)
		}
		seen[key] = true
		if key == "reports" && !report {
			if err := validateReports(decoder); err != nil {
				return err
			}
			continue
		}
		if !allowedField(key, report) {
			return fmt.Errorf("unknown publication field %q", key)
		}
		value, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("publication value: %w", err)
		}
		if value == nil {
			return fmt.Errorf("null publication field %q", key)
		}
		if _, composite := value.(json.Delim); composite {
			return fmt.Errorf("scalar publication field %q required", key)
		}
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	expected := 4
	if report {
		expected = 3
	}
	if len(seen) != expected {
		return fmt.Errorf("missing publication fields")
	}
	return nil
}

func allowedField(key string, report bool) bool {
	if report {
		return key == "path" || key == "format" || key == "sha256"
	}
	return key == "schema_version" || key == "scan_id" || key == "started_at"
}

func validateReports(decoder *json.Decoder) error {
	start, err := decoder.Token()
	if err != nil || start != json.Delim('[') {
		return fmt.Errorf("reports array required")
	}
	count := 0
	for decoder.More() {
		count++
		if count > MaxEntries {
			return fmt.Errorf("publication report limit exceeded")
		}
		if err := validateObject(decoder, true); err != nil {
			return err
		}
	}
	_, err = decoder.Token()
	return err
}

// encoding/json replaces lone surrogate escapes. Reject them before decoding
// so malformed path bytes cannot silently become a different valid filename.
func validateSurrogates(data []byte) error {
	for i := 0; i < len(data); i++ {
		if data[i] != '\\' {
			continue
		}
		i++
		if i >= len(data) || data[i] != 'u' {
			continue
		}
		value, err := strconv.ParseUint(string(data[i+1:i+5]), 16, 16)
		if err != nil {
			return fmt.Errorf("invalid unicode escape: %w", err)
		}
		i += 4
		if value >= 0xdc00 && value <= 0xdfff {
			return fmt.Errorf("unpaired JSON surrogate")
		}
		if value < 0xd800 || value > 0xdbff {
			continue
		}
		if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
			return fmt.Errorf("unpaired JSON surrogate")
		}
		low, err := strconv.ParseUint(string(data[i+3:i+7]), 16, 16)
		if err != nil || low < 0xdc00 || low > 0xdfff {
			return fmt.Errorf("unpaired JSON surrogate")
		}
		i += 6
	}
	return nil
}
