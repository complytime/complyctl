#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# register-bundle-policy.sh — register a mounted Gemara policy bundle in the
# workspace complytime.yaml `policies:` list.
#
# Usage:
#   register-bundle-policy.sh <config-file> <bundle-name>
#
# Contract:
#   On success the helper writes exactly one token to stdout and nothing else:
#     inserted  a new two-line policy item was written under `policies:`
#     present   an exact matching item already lives under `policies:`
#     misfiled  an exact matching item exists under another top-level block;
#               a warning naming the line and block is written to stderr and
#               the item is NOT duplicated
#   Warnings and errors go to stderr. Exit 0 on success or no-op; exit 2
#   for invalid usage or bundle name; exit 1 for a missing/unreadable
#   config, an unproducible config shape, or an I/O failure.
#
# Supported config convention:
#   LF line endings, column-0 top-level keys (`policies:`, `complypacks:`,
#   `targets:`), and two-space-indented list items:
#
#     policies:
#       - url: http://localhost:8765/policies/<name>
#         id: <name>
#
#   Flow-style sections, CRLF line endings, tabs, and inline-key comments are
#   out of scope. A non-empty flow-style or scalar `policies:` value is
#   rejected rather than rewritten.
#
# Dependencies: POSIX awk, grep, and GNU coreutils (`stat -c`, `mktemp`,
# `chmod`, `mv`).

set -euo pipefail

if [[ $# -ne 2 ]]; then
    echo "usage: $(basename "$0") <config-file> <bundle-name>" >&2
    exit 2
fi

config_file=$1
bundle_name=$2

if [[ ! "${bundle_name}" =~ ^[a-zA-Z0-9_-]+$ ]]; then
    echo "error: invalid bundle name '${bundle_name}'" \
        "(allowed characters: A-Z a-z 0-9 _ -)" >&2
    exit 2
fi

if [[ ! -f "${config_file}" ]]; then
    echo "error: config file not found: ${config_file}" >&2
    exit 1
fi
if [[ ! -r "${config_file}" ]]; then
    echo "error: config file not readable: ${config_file}" >&2
    exit 1
fi

# Shared policy URL prefix. The rendered line and the awk insertion use the
# same value so detection cannot drift from insertion.
policy_url_prefix="http://localhost:8765/policies"

# Exact rendered policy URL line. Matching is whole-line (-x) and fixed-string
# (-F) so registering `foo` is not suppressed by an existing `foo-bar` entry.
url_line="  - url: ${policy_url_prefix}/${bundle_name}"

if grep -qxF -- "${url_line}" "${config_file}"; then
    # Locate every matching line and the top-level block enclosing it. Any
    # match inside `policies:` means the bundle is already registered.
    matches="$(awk -v target="${url_line}" '
        /^[A-Za-z_][A-Za-z0-9_.-]*:/ {
            key = $0
            sub(/:.*/, "", key)
            block = key
        }
        $0 == target {
            print NR "\t" (block == "" ? "(document root)" : block)
        }
    ' "${config_file}")"

    policies_match=false
    misfiled_line=""
    misfiled_block=""
    while IFS=$'\t' read -r match_line match_block; do
        if [[ "${match_block}" == "policies" ]]; then
            policies_match=true
            continue
        fi
        if [[ -z "${misfiled_line}" ]]; then
            misfiled_line="${match_line}"
            misfiled_block="${match_block}"
        fi
    done <<< "${matches}"

    if [[ "${policies_match}" == true ]]; then
        if [[ -n "${misfiled_line}" ]]; then
            echo "warning: ${bundle_name} is also present at line ${misfiled_line}" \
                "under '${misfiled_block}:' instead of 'policies:';" \
                "not removing it." >&2
        fi
        printf '%s\n' present
        exit 0
    fi

    echo "warning: ${bundle_name} is already registered at line ${misfiled_line}" \
        "under '${misfiled_block}:' instead of 'policies:';" \
        "not adding a duplicate." >&2
    printf '%s\n' misfiled
    exit 0
else
    grep_status=$?
    if [[ ${grep_status} -ne 1 ]]; then
        echo "error: failed to read ${config_file}" >&2
        exit 1
    fi
fi

# Insert the item inside the `policies:` block, handling an existing list,
# `policies: []`, and a missing `policies:` key. Never emit a bare top-level
# sequence. Handles `policies:` as the final block via the END flush.
mode=$(stat -c '%a' "${config_file}")
tmp=$(mktemp "${config_file}.tmp.XXXXXX")
trap 'rm -f "${tmp}"' EXIT

# Detect a genuine top-level `policies:` key once, using the same column-0
# notion the awk pass uses (`^[A-Za-z_][A-Za-z0-9_.-]*:`). Without this, a
# `targets:` block that precedes the real `policies:` block would fabricate a
# duplicate top-level key, which the config parser rejects.
has_policies=0
if grep -q -- '^policies:' "${config_file}"; then
    has_policies=1
fi

if awk -v name="${bundle_name}" -v prefix="${policy_url_prefix}" \
        -v has_policies="${has_policies}" '
    BEGIN {
        entry1 = "  - url: " prefix "/" name
        entry2 = "    id: " name
        found_policies = 0
        in_policies = 0
        inserted = 0
        bad = 0
        nbuf = 0
    }

    function flush_entry() {
        if (!inserted) {
            print entry1
            print entry2
            inserted = 1
        }
    }

    function flush_buf(    i) {
        for (i = 1; i <= nbuf; i++) {
            print buf[i]
        }
        nbuf = 0
    }

    {
        line = $0
        last_line = line

        if (line ~ /^[A-Za-z_][A-Za-z0-9_.-]*:/) {
            key = line
            sub(/:.*/, "", key)

            if (key == "policies" && !found_policies) {
                found_policies = 1
                if (line ~ /^policies:[[:space:]]*\[[[:space:]]*\][[:space:]]*$/) {
                    print "policies:"
                    print entry1
                    print entry2
                    inserted = 1
                    in_policies = 1
                } else if (line ~ /^policies:[[:space:]]*[^[:space:]#]/) {
                    bad = 1
                    exit 3
                } else {
                    print line
                    in_policies = 1
                }
                next
            }

            if (in_policies) {
                flush_entry()
                flush_buf()
                in_policies = 0
            }

            if (key == "targets" && !found_policies && !has_policies) {
                print "policies:"
                print entry1
                print entry2
                found_policies = 1
                inserted = 1
            }

            print line
            next
        }

        if (in_policies) {
            if (line ~ /^[[:space:]]*$/) {
                buf[++nbuf] = line
                next
            }
            if (nbuf > 0) {
                flush_buf()
            }
            print line
            next
        }

        print line
    }

    END {
        if (bad) {
            exit 3
        }
        if (in_policies) {
            flush_entry()
            flush_buf()
        }
        if (!found_policies) {
            if (NR > 0 && last_line !~ /^[[:space:]]*$/) {
                print ""
            }
            print "policies:"
            print entry1
            print entry2
        }
    }
' "${config_file}" > "${tmp}"; then
    :
else
    awk_status=$?
    if [[ ${awk_status} -eq 3 ]]; then
        echo "error: unsupported flow-style or scalar policies value in ${config_file}" >&2
    else
        echo "error: could not produce a valid policies: block in ${config_file}" >&2
    fi
    exit 1
fi

chmod "${mode}" "${tmp}"
mv "${tmp}" "${config_file}"
trap - EXIT

printf '%s\n' inserted
