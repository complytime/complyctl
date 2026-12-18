# Spec Delta

## Purpose

Check and repair project SPDX headers without allowing selected paths
or file errors to expose or damage unrelated developer files.

## ADDED Requirements

### Requirement: FR-001 Confine file access to the hook checkout

The hook MUST confine reads and writes to the checkout containing
its script. It MUST reject paths outside that root and repository
metadata paths before reading or changing their content. Relative
paths MUST retain invocation-directory semantics; absolute paths
inside the root MUST remain usable.

#### Scenario: Supported source is inside the checkout

- **GIVEN** a regular Python source inside the hook checkout
- **WHEN** it is selected by a relative or absolute in-root path
- **THEN** the hook checks its header normally

#### Scenario: Traversal or an absolute path escapes the checkout

- **GIVEN** a source file outside the hook checkout
- **WHEN** its escaping relative or absolute path is supplied
- **THEN** the hook reports a nonzero failure
- **AND** it does not read or change that file's content

#### Scenario: Repository metadata resembles source

- **GIVEN** a Python-named file below a `.git` path component
- **WHEN** it is selected
- **THEN** the hook refuses access and leaves its bytes unchanged

### Requirement: FR-002 Refuse redirected and special-file access

The hook MUST reject symlink components, non-regular files, and
multiply linked files before content access. File access MUST NOT
follow a concurrently substituted symlink outside the root.

#### Scenario: File or ancestor is a symlink

- **GIVEN** a selected file or ancestor is a symlink
- **WHEN** the hook attempts to check it
- **THEN** access fails without opening the symlink target's content

#### Scenario: Selected file is not an independent regular file

- **GIVEN** a selected path is a directory, FIFO, or hard-linked file
- **WHEN** the hook processes it
- **THEN** it reports failure without blocking or modifying content

### Requirement: FR-003 Preserve supported header repairs

The hook MUST retain Apache-2.0 header checks for Go, Python, and
shell files. It MUST preserve shebang placement, compliant content,
and file mode. Unsupported extensions MUST be skipped without
content access. Hook stages, exclusions, and revisions MUST remain
unchanged, including vendor exclusion at the hook layer only.

#### Scenario: Supported file lacks a header

- **GIVEN** a supported regular source file without a project header
- **WHEN** the hook processes it
- **THEN** it adds the header, preserves its body and mode, and exits 1
- **AND** a shebang remains the first line

#### Scenario: Repaired or compliant file is checked again

- **GIVEN** a source file with a compliant header
- **WHEN** the hook processes it
- **THEN** its bytes remain unchanged and the hook exits 0

#### Scenario: Unsupported file is selected

- **GIVEN** a selected file with an unsupported extension
- **WHEN** the hook processes it
- **THEN** it skips that input without reading or changing content

### Requirement: FR-004 Report operational failures truthfully

Read or decode failures MUST prevent repair attempts. Write failures
MUST produce nonzero status and MUST NOT report a successful repair.
Independent valid inputs MUST still be processed. The final status
MUST be 1 if any repair or error occurred, otherwise 0.

#### Scenario: Reading or decoding fails

- **GIVEN** a supported input cannot be read or decoded
- **WHEN** the hook processes it
- **THEN** it reports the failure without attempting to write it
- **AND** its original bytes remain unchanged

#### Scenario: Writing fails

- **GIVEN** a selected file needs a header but cannot be written
- **WHEN** repair is attempted
- **THEN** the hook returns 1 and identifies the failed input
- **AND** it does not print a successful repair message for that file

#### Scenario: Batch contains invalid and valid inputs

- **GIVEN** an invalid path and an independent repairable source
- **WHEN** both are selected
- **THEN** the hook refuses the invalid path and repairs the source
- **AND** it returns 1 and a later compliant-only run returns 0
