// SPDX-License-Identifier: Apache-2.0

package cli

import "errors"

// reportedCleanError is created only after the selected cleanup document fully
// writes. A failed writer must never suppress the executable's last-resort sinks.
type reportedCleanError struct{ cause error }

func (e reportedCleanError) Error() string { return e.cause.Error() }
func (e reportedCleanError) Unwrap() error { return e.cause }

// CleanupDiagnosticsReported identifies cleanup errors whose complete selected
// output was successfully emitted. It does not change exit status or raw causes.
func CleanupDiagnosticsReported(err error) bool {
	var reported reportedCleanError
	return errors.As(err, &reported)
}
