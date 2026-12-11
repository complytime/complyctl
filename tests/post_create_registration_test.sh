#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Offline regression suite for the devcontainer bundle-registration helper
# (.devcontainer/scripts/register-bundle-policy.sh), OpenSpec change
# fix-post-create-policy-anchor (issue #749).
#
# Covers FR-001..FR-005 from
# openspec/changes/fix-post-create-policy-anchor/specs/devcontainer-bundle-registration/spec.md:
#   - policies-block placement across section orderings (FR-001)
#   - section shapes: policies: [], missing key, EOF append (FR-002)
#   - idempotency, substring collision, pre-misfiled warning (FR-003)
#   - atomic rewrite: mode preservation, deterministic abort (FR-004)
#   - negative control proving the old ^targets:-anchored logic fails (FR-005)
#   - static wiring assertions for post-create.sh Step 4b (task 5.1)
#   - review regressions: targets-before-policies duplicate key (A-1),
#     present-plus-stale-copy warning (A-2)
#
# Requirements: bash, awk, grep, sed, GNU coreutils (mktemp, stat -c, cmp,
# cp, chmod, cat), GNU findutils (find). No network, Docker, registry,
# credentials, Go, jq, or YAML tooling.
# Every fixture is a per-case copy generated under mktemp -d from
# tests/cross-repo/testdata/complytime.yaml; committed fixtures are never
# mutated.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
HELPER="${REPO_ROOT}/.devcontainer/scripts/register-bundle-policy.sh"
POST_CREATE="${REPO_ROOT}/.devcontainer/scripts/post-create.sh"
SHIPPED_FIXTURE="${REPO_ROOT}/tests/cross-repo/testdata/complytime.yaml"

for tool in awk grep sed cmp stat find mktemp chmod cp cat; do
    command -v "${tool}" >/dev/null 2>&1 || {
        echo "Missing prerequisite: ${tool}" >&2
        exit 1
    }
done
# GNU coreutils stat (-c '%a') is required for the mode-preservation case.
stat -c '%a' "${SHIPPED_FIXTURE}" >/dev/null || {
    echo "GNU coreutils stat (-c '%a') is required" >&2
    exit 1
}

WORK=$(mktemp -d)
trap 'rm -rf "${WORK}"' EXIT

PASSED=0
FAILED=0
CASE_FAILED=0

HELPER_STATUS=0
HELPER_STDOUT=""
HELPER_STDERR=""

pass() {
    PASSED=$((PASSED + 1))
    echo "PASS: $1"
}

fail() {
    FAILED=$((FAILED + 1))
    echo "FAIL: $1" >&2
}

# assert <description> <command...> — record a failed assertion without
# aborting the case, so every check in a failing case gets reported.
assert() {
    local desc="$1"
    shift
    if "$@"; then
        return 0
    fi
    echo "    assertion failed: ${desc}" >&2
    CASE_FAILED=1
}

# assert_not <description> <command...> — the command must fail.
assert_not() {
    local desc="$1"
    shift
    if "$@" >/dev/null 2>&1; then
        echo "    assertion failed (expected failure): ${desc}" >&2
        CASE_FAILED=1
    fi
}

contains() { # contains <haystack> <needle>
    [[ "$1" == *"$2"* ]]
}

line_matches() { # line_matches <haystack> <extended-regex> — some line matches
    printf '%s\n' "$1" | grep -Eq -- "$2"
}

# run_helper <config-file> <bundle-name> — invoke the real helper with stdout
# and stderr captured separately. Contract: exactly one stdout token
# (inserted|present|misfiled), warnings on stderr, exit 0 on success or no-op.
run_helper() {
    HELPER_STATUS=0
    HELPER_STDOUT="$("${HELPER}" "$1" "$2" 2>"${WORK}/.helper.err")" || HELPER_STATUS=$?
    HELPER_STDERR="$(cat "${WORK}/.helper.err")"
}

count_exact() { # count_exact <file> <line> — exact whole-line match count
    grep -cxF -- "$2" "$1" || true
}

count_regex() { # count_regex <file> <pattern> — matching line count
    grep -cE -- "$2" "$1" || true
}

# assert_policy_entry <config> <bundle> — the exact two-line item exists
# exactly once, correctly indented, with the id line immediately after the url
# line, directly inside the top-level policies: block. This is the case-(a)
# placement assertion that the FR-005 negative control must fail for the old
# logic.
assert_policy_entry() {
    awk -v name="$2" '
        BEGIN {
            url = "  - url: http://localhost:8765/policies/" name
            id = "    id: " name
            count = 0
            bad = 0
            block = ""
        }
        /^[A-Za-z_][A-Za-z0-9_.-]*:/ {
            key = $0
            sub(/:.*/, "", key)
            block = key
        }
        $0 == url {
            count++
            if (block != "policies") bad = 1
            if ((getline nxt) <= 0 || nxt != id) bad = 1
        }
        END { exit (count == 1 && bad == 0) ? 0 : 1 }
    ' "$1"
}

# entry_block <config> <bundle> — top-level block enclosing the exact url line.
entry_block() {
    awk -v name="$2" '
        BEGIN { url = "  - url: http://localhost:8765/policies/" name }
        /^[A-Za-z_][A-Za-z0-9_.-]*:/ {
            key = $0
            sub(/:.*/, "", key)
            block = key
        }
        $0 == url {
            print (block == "" ? "(document root)" : block)
            exit
        }
    ' "$1"
}

# top_block <file> <key> — the top-level block for <key>: its header line
# through the line before the next column-0 key (or EOF).
top_block() {
    awk -v key="$2" '
        !seen && $0 == key ":" { seen = 1; print; next }
        seen && /^[A-Za-z_][A-Za-z0-9_.-]*:/ { exit }
        seen { print }
    ' "$1"
}

# assert_blocks_unchanged <pre> <post> <key>... — each named top-level block is
# byte-identical between the pre and post images.
assert_blocks_unchanged() {
    local pre="$1" post="$2" key
    shift 2
    for key in "$@"; do
        top_block "${pre}" "${key}" >"${WORK}/.pre.block" || return 1
        top_block "${post}" "${key}" >"${WORK}/.post.block" || return 1
        assert "block '${key}:' unchanged" cmp "${WORK}/.pre.block" "${WORK}/.post.block"
    done
}

# stripped_image <file> <out> <bundle>... — copy of <file> with each bundle's
# exact two entry lines removed.
stripped_image() {
    local file="$1" out="$2" bundle url id
    shift 2
    cp "${file}" "${out}" || return 1
    for bundle in "$@"; do
        url="  - url: http://localhost:8765/policies/${bundle}"
        id="    id: ${bundle}"
        grep -vxF -- "${url}" "${out}" >"${out}.s" || return 1
        grep -vxF -- "${id}" "${out}.s" >"${out}" || return 1
        rm -f "${out}.s"
    done
}

# assert_only_entries_added <pre> <post> <bundle>... — deleting the exact entry
# lines from the post image must reproduce the pre image byte-for-byte: the
# rewrite changed nothing except adding those lines.
assert_only_entries_added() {
    local pre="$1" post="$2"
    shift 2
    stripped_image "${post}" "${WORK}/.post.stripped" "$@" || return 1
    assert "only the entry lines were added" cmp "${pre}" "${WORK}/.post.stripped"
}

# old_buggy_register reproduces the pre-fix Step 4b logic from
# .devcontainer/scripts/post-create.sh (issue #749): an unanchored substring
# presence guard plus insertion before the first ^targets: line, falling back
# to a bare top-level sequence appended at EOF when no targets: exists. Kept
# close to the original so the FR-005 negative control exercises the actual
# historical defect, not an approximation of it.
old_buggy_register() { # old_buggy_register <config> <bundle>
    local config="$1" name="$2"
    if grep -q "http://localhost:8765/policies/${name}" "${config}" 2>/dev/null; then
        return 0
    fi
    if grep -q "^targets:" "${config}" 2>/dev/null; then
        awk -v name="${name}" '
            /^targets:/ {
                print "  - url: http://localhost:8765/policies/" name
                print "    id: " name
            }
            { print }
        ' "${config}" >"${config}.old.tmp" \
            && mv "${config}.old.tmp" "${config}"
    else
        printf '  - url: http://localhost:8765/policies/%s\n    id: %s\n' \
            "${name}" "${name}" >>"${config}"
    fi
}

fixture_path() { printf '%s\n' "${WORK}/$1"; }

fixture_copy() { # fixture_copy <name> — verbatim copy of the shipped config
    cp "${SHIPPED_FIXTURE}" "${WORK}/$1" || return 1
    fixture_path "$1"
}

# fixture_from_blocks <name> <key>... — shipped top-level blocks in the given
# order (used to reorder sections while keeping shipped content).
fixture_from_blocks() {
    local name="$1" key
    shift
    : >"${WORK}/${name}" || return 1
    for key in "$@"; do
        top_block "${SHIPPED_FIXTURE}" "${key}" >>"${WORK}/${name}" || return 1
    done
    fixture_path "${name}"
}

fixture_empty_flow() { # policies: [] followed by the other shipped sections
    {
        printf 'policies: []\n\n'
        top_block "${SHIPPED_FIXTURE}" complypacks
        top_block "${SHIPPED_FIXTURE}" targets
    } >"${WORK}/$1" || return 1
    fixture_path "$1"
}

fixture_scalar_policies() { # scalar policies value — unproducible shape
    {
        printf 'policies: not-a-list\n\n'
        top_block "${SHIPPED_FIXTURE}" complypacks
        top_block "${SHIPPED_FIXTURE}" targets
    } >"${WORK}/$1" || return 1
    fixture_path "$1"
}

fixture_misfiled() { # exact two-line policy item misfiled under complypacks:
    local name="misfiled-bundle"
    {
        top_block "${SHIPPED_FIXTURE}" policies
        top_block "${SHIPPED_FIXTURE}" complypacks | awk \
            -v url="  - url: http://localhost:8765/policies/${name}" \
            -v id="    id: ${name}" '
            { print }
            /^complypacks:$/ { print url; print id }
        '
        top_block "${SHIPPED_FIXTURE}" targets
    } >"${WORK}/$1" || return 1
    fixture_path "$1"
}

fixture_targets_first() { # targets: block before a real policies: block (A-1)
    {
        top_block "${SHIPPED_FIXTURE}" targets
        printf '\n'
        top_block "${SHIPPED_FIXTURE}" policies
    } >"${WORK}/$1" || return 1
    fixture_path "$1"
}

fixture_targets_first_flow() { # targets: block before a policies: [] value (A-1)
    {
        top_block "${SHIPPED_FIXTURE}" targets
        printf '\n'
        printf 'policies: []\n'
    } >"${WORK}/$1" || return 1
    fixture_path "$1"
}

fixture_dual() { # exact two-line item under BOTH policies: and complypacks: (A-2)
    local name="dual"
    {
        top_block "${SHIPPED_FIXTURE}" policies | awk \
            -v url="  - url: http://localhost:8765/policies/${name}" \
            -v id="    id: ${name}" '
            { print }
            /^policies:$/ { print url; print id }
        '
        top_block "${SHIPPED_FIXTURE}" complypacks | awk \
            -v url="  - url: http://localhost:8765/policies/${name}" \
            -v id="    id: ${name}" '
            { print }
            /^complypacks:$/ { print url; print id }
        '
        top_block "${SHIPPED_FIXTURE}" targets
    } >"${WORK}/$1" || return 1
    fixture_path "$1"
}

case_a() { # FR-001: shipped ordering policies -> complypacks -> targets
    local cfg
    cfg=$(fixture_copy case-a) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    run_helper "${cfg}" new-bundle-a
    assert "a: helper exits 0" test "${HELPER_STATUS}" -eq 0
    assert "a: stdout token is exactly 'inserted'" test "${HELPER_STDOUT}" = "inserted"
    assert "a: entry lands inside top-level policies:" assert_policy_entry "${cfg}" new-bundle-a
    assert_blocks_unchanged "${cfg}.pre" "${cfg}" complypacks targets || return 1
    assert_only_entries_added "${cfg}.pre" "${cfg}" new-bundle-a
}

case_b() { # FR-001: complypacks before policies
    local cfg
    cfg=$(fixture_from_blocks case-b complypacks policies targets) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    run_helper "${cfg}" new-bundle-b
    assert "b: helper exits 0" test "${HELPER_STATUS}" -eq 0
    assert "b: stdout token is exactly 'inserted'" test "${HELPER_STDOUT}" = "inserted"
    assert "b: entry lands inside top-level policies:" assert_policy_entry "${cfg}" new-bundle-b
    assert_blocks_unchanged "${cfg}.pre" "${cfg}" complypacks targets || return 1
    assert_only_entries_added "${cfg}.pre" "${cfg}" new-bundle-b
}

case_c() { # FR-001: policies as the final block, no targets
    local cfg
    cfg=$(fixture_from_blocks case-c complypacks policies) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    run_helper "${cfg}" new-bundle-c
    assert "c: helper exits 0" test "${HELPER_STATUS}" -eq 0
    assert "c: stdout token is exactly 'inserted'" test "${HELPER_STDOUT}" = "inserted"
    assert "c: entry appended inside policies: at end of file" \
        assert_policy_entry "${cfg}" new-bundle-c
    assert_blocks_unchanged "${cfg}.pre" "${cfg}" complypacks || return 1
    assert_only_entries_added "${cfg}.pre" "${cfg}" new-bundle-c
}

case_d() { # FR-002: policies: [] replaced in place with a valid block
    local cfg
    cfg=$(fixture_empty_flow case-d) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    run_helper "${cfg}" new-bundle-d
    assert "d: helper exits 0" test "${HELPER_STATUS}" -eq 0
    assert "d: stdout token is exactly 'inserted'" test "${HELPER_STDOUT}" = "inserted"
    assert "d: entry lands inside the converted policies: block" \
        assert_policy_entry "${cfg}" new-bundle-d
    assert "d: empty flow list is gone" assert_not grep -qxF 'policies: []' "${cfg}"
    assert "d: policies header present" grep -qx 'policies:' "${cfg}"
    assert "d: no bare top-level sequence" test "$(count_regex "${cfg}" '^-')" -eq 0
    assert "d: header is immediately followed by the entry" \
        awk -v name=new-bundle-d '
            BEGIN { url = "  - url: http://localhost:8765/policies/" name }
            /^policies:$/ { if ((getline nxt) <= 0 || nxt != url) bad = 1 }
            END { exit bad ? 1 : 0 }
        ' "${cfg}"
    assert_blocks_unchanged "${cfg}.pre" "${cfg}" complypacks targets || return 1
    # Normalizing pre (`policies: []` -> `policies:`) and stripping the entry
    # from post must yield identical bytes: nothing else changed.
    sed 's/^policies: \[\]$/policies:/' "${cfg}.pre" >"${WORK}/.d.pre.norm" || return 1
    stripped_image "${cfg}" "${WORK}/.d.post.stripped" new-bundle-d || return 1
    assert "d: only the flow-list conversion and entry changed" \
        cmp "${WORK}/.d.pre.norm" "${WORK}/.d.post.stripped"
}

case_e() { # FR-002: targets present, no policies key — block created before targets
    local cfg
    cfg=$(fixture_from_blocks case-e complypacks targets) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    run_helper "${cfg}" new-bundle-e
    assert "e: helper exits 0" test "${HELPER_STATUS}" -eq 0
    assert "e: stdout token is exactly 'inserted'" test "${HELPER_STDOUT}" = "inserted"
    assert "e: entry lands inside the created policies: block" \
        assert_policy_entry "${cfg}" new-bundle-e
    assert "e: no bare top-level sequence" test "$(count_regex "${cfg}" '^-')" -eq 0
    # The check must run before the shift rule: at the targets line, p1 is the
    # id line, p2 the url line, p3 the policies header.
    # shellcheck disable=SC2016
    assert "e: policies block directly precedes the first column-0 targets:" \
        awk -v url='  - url: http://localhost:8765/policies/new-bundle-e' \
            -v id='    id: new-bundle-e' '
            /^targets:$/ && !checked {
                checked = 1
                if (p3 != "policies:" || p2 != url || p1 != id) bad = 1
            }
            { p3 = p2; p2 = p1; p1 = $0 }
            END { exit (checked && !bad) ? 0 : 1 }
        ' "${cfg}"
    assert_blocks_unchanged "${cfg}.pre" "${cfg}" complypacks targets || return 1
    # Normalizing pre (insert a `policies:` header before the first column-0
    # targets:) and stripping the entry from post must yield identical bytes.
    awk '/^targets:/ && !done { print "policies:"; done = 1 } { print }' \
        "${cfg}.pre" >"${WORK}/.e.pre.norm" || return 1
    stripped_image "${cfg}" "${WORK}/.e.post.stripped" new-bundle-e || return 1
    assert "e: only the policies block insertion changed" \
        cmp "${WORK}/.e.pre.norm" "${WORK}/.e.post.stripped"
}

case_f() { # FR-003: idempotent re-run
    local cfg
    cfg=$(fixture_copy case-f) || return 1
    run_helper "${cfg}" repeat-bundle
    assert "f: first run exits 0" test "${HELPER_STATUS}" -eq 0
    assert "f: first run reports inserted" test "${HELPER_STDOUT}" = "inserted"
    cp "${cfg}" "${cfg}.once" || return 1
    run_helper "${cfg}" repeat-bundle
    assert "f: second run exits 0" test "${HELPER_STATUS}" -eq 0
    assert "f: second run reports present" test "${HELPER_STDOUT}" = "present"
    assert "f: second run is a byte-identical no-op" cmp "${cfg}.once" "${cfg}"
    assert "f: exactly one entry under policies:" assert_policy_entry "${cfg}" repeat-bundle
}

case_g() { # FR-003: substring collision — foo is not suppressed by foo-bar
    local cfg
    cfg=$(fixture_copy case-g) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    run_helper "${cfg}" foo-bar
    assert "g: foo-bar exits 0" test "${HELPER_STATUS}" -eq 0
    assert "g: foo-bar reports inserted" test "${HELPER_STDOUT}" = "inserted"
    run_helper "${cfg}" foo
    assert "g: foo exits 0" test "${HELPER_STATUS}" -eq 0
    assert "g: foo reports inserted (not suppressed by foo-bar)" \
        test "${HELPER_STDOUT}" = "inserted"
    assert "g: foo-bar entry present exactly once under policies:" \
        assert_policy_entry "${cfg}" foo-bar
    assert "g: foo entry present exactly once under policies:" \
        assert_policy_entry "${cfg}" foo
    assert_only_entries_added "${cfg}.pre" "${cfg}" foo-bar foo
}

case_h() { # FR-003: pre-misfiled entry warns without duplicating (misfiled)
    local cfg
    cfg=$(fixture_misfiled case-h) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    run_helper "${cfg}" misfiled-bundle
    assert "h: helper exits 0 (warning-only baseline)" test "${HELPER_STATUS}" -eq 0
    assert "h: stdout token is exactly 'misfiled'" test "${HELPER_STDOUT}" = "misfiled"
    assert "h: warning on stderr names the bundle" contains "${HELPER_STDERR}" "misfiled-bundle"
    assert "h: warning on stderr names line and block" \
        line_matches "${HELPER_STDERR}" "line [0-9]+ under 'complypacks:'"
    assert "h: file unchanged (no self-heal)" cmp "${cfg}.pre" "${cfg}"
    assert "h: misfiled entry not duplicated" \
        test "$(count_exact "${cfg}" '  - url: http://localhost:8765/policies/misfiled-bundle')" -eq 1
    assert_not "h: misfiled entry is not added under policies:" \
        assert_policy_entry "${cfg}" misfiled-bundle
}

case_i() { # FR-002: no targets and no policies — append a valid block at EOF
    local cfg expected
    cfg=$(fixture_from_blocks case-i complypacks) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    run_helper "${cfg}" eof-bundle
    assert "i: helper exits 0" test "${HELPER_STATUS}" -eq 0
    assert "i: stdout token is exactly 'inserted'" test "${HELPER_STDOUT}" = "inserted"
    assert "i: entry lands inside the appended policies: block" \
        assert_policy_entry "${cfg}" eof-bundle
    assert "i: no bare top-level sequence" test "$(count_regex "${cfg}" '^-')" -eq 0
    # The shipped complypacks block ends with a blank separator line, which
    # the helper keeps as the separator for the appended block.
    expected="${WORK}/case-i.expected"
    {
        cat "${cfg}.pre"
        printf 'policies:\n'
        printf '  - url: http://localhost:8765/policies/eof-bundle\n'
        printf '    id: eof-bundle\n'
    } >"${expected}" || return 1
    assert "i: valid policies block appended at EOF" cmp "${expected}" "${cfg}"
    assert_blocks_unchanged "${cfg}.pre" "${cfg}" complypacks || return 1
}

case_j() { # invalid bundle name — non-zero exit, stderr, file untouched
    local cfg
    cfg=$(fixture_copy case-j) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    run_helper "${cfg}" "bad name"
    assert "j: space in bundle name exits non-zero" test "${HELPER_STATUS}" -ne 0
    assert "j: space in bundle name reports on stderr" test -n "${HELPER_STDERR}"
    assert "j: space in bundle name writes no stdout token" test -z "${HELPER_STDOUT}"
    assert "j: file untouched (space)" cmp "${cfg}.pre" "${cfg}"
    run_helper "${cfg}" "bad/name"
    assert "j: slash in bundle name exits non-zero" test "${HELPER_STATUS}" -ne 0
    assert "j: slash in bundle name reports on stderr" test -n "${HELPER_STDERR}"
    assert "j: file untouched (slash)" cmp "${cfg}.pre" "${cfg}"
}

case_k() { # FR-004: file mode preserved across the atomic replace
    local cfg mode_before mode_after
    cfg=$(fixture_copy case-k) || return 1
    chmod 0640 "${cfg}" || return 1
    mode_before=$(stat -c '%a' "${cfg}") || return 1
    run_helper "${cfg}" mode-bundle
    assert "k: helper exits 0" test "${HELPER_STATUS}" -eq 0
    assert "k: stdout token is exactly 'inserted'" test "${HELPER_STDOUT}" = "inserted"
    assert "k: entry lands inside policies:" assert_policy_entry "${cfg}" mode-bundle
    mode_after=$(stat -c '%a' "${cfg}") || return 1
    assert "k: mode ${mode_before} preserved across the atomic replace" \
        test "${mode_before}" = "${mode_after}"
    assert "k: mode is exactly 640" test "${mode_after}" = "640"
}

case_l() { # FR-004: deterministic abort leaves the original intact, no residue
    local cfg fault_bin leftovers
    cfg=$(fixture_copy case-l) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    fault_bin="${WORK}/fault-bin"
    mkdir -p "${fault_bin}" || return 1
    printf '#!/usr/bin/env bash\nexit 1\n' >"${fault_bin}/mv" || return 1
    chmod +x "${fault_bin}/mv" || return 1
    HELPER_STATUS=0
    HELPER_STDOUT=""
    HELPER_STDERR=""
    HELPER_STDOUT="$(PATH="${fault_bin}:${PATH}" "${HELPER}" "${cfg}" abort-bundle \
        2>"${WORK}/case-l.err")" || HELPER_STATUS=$?
    HELPER_STDERR="$(cat "${WORK}/case-l.err")"
    assert "l: failing mv aborts the helper" test "${HELPER_STATUS}" -ne 0
    assert "l: no stdout token on abort" test -z "${HELPER_STDOUT}"
    assert "l: original config byte-identical" cmp "${cfg}.pre" "${cfg}"
    leftovers="$(find "$(dirname "${cfg}")" -maxdepth 1 -name '*.tmp*' -print)" || return 1
    assert "l: no same-directory temp file remains" test -z "${leftovers}"
}

case_m() { # unproducible shape: scalar policies value rejected, file intact
    local cfg
    cfg=$(fixture_scalar_policies case-m) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    run_helper "${cfg}" scalar-bundle
    assert "m: scalar policies value exits non-zero" test "${HELPER_STATUS}" -ne 0
    assert "m: rejection reported on stderr" test -n "${HELPER_STDERR}"
    assert "m: no stdout token" test -z "${HELPER_STDOUT}"
    assert "m: file untouched" cmp "${cfg}.pre" "${cfg}"
}

case_n() { # review A-1: targets: before policies: must not duplicate the key
    local cfg sub
    cfg=$(fixture_targets_first case-n) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    run_helper "${cfg}" new-bundle-n
    assert "n: helper exits 0" test "${HELPER_STATUS}" -eq 0
    assert "n: stdout token is exactly 'inserted'" test "${HELPER_STDOUT}" = "inserted"
    assert "n: exactly one top-level policies: key (no duplicate)" \
        test "$(count_regex "${cfg}" '^policies:')" -eq 1
    assert "n: new entry lands inside the existing policies: block" \
        assert_policy_entry "${cfg}" new-bundle-n
    assert_blocks_unchanged "${cfg}.pre" "${cfg}" targets || return 1
    assert_only_entries_added "${cfg}.pre" "${cfg}" new-bundle-n
    # Sub-check: same ordering with a policies: [] value instead of a list.
    # The flow list must convert in place, again without a duplicate key.
    sub=$(fixture_targets_first_flow case-n-flow) || return 1
    cp "${sub}" "${sub}.pre" || return 1
    run_helper "${sub}" new-bundle-n-flow
    assert "n: flow fixture exits 0" test "${HELPER_STATUS}" -eq 0
    assert "n: flow fixture reports inserted" test "${HELPER_STDOUT}" = "inserted"
    assert "n: flow fixture has exactly one policies: key" \
        test "$(count_regex "${sub}" '^policies:')" -eq 1
    assert "n: flow fixture entry lands inside the converted policies: block" \
        assert_policy_entry "${sub}" new-bundle-n-flow
    assert_not "n: flow list converted in place" grep -qxF 'policies: []' "${sub}"
    assert_blocks_unchanged "${sub}.pre" "${sub}" targets || return 1
    sed 's/^policies: \[\]$/policies:/' "${sub}.pre" >"${WORK}/.nf.pre.norm" || return 1
    stripped_image "${sub}" "${WORK}/.nf.post.stripped" new-bundle-n-flow || return 1
    assert "n: flow fixture only gained the converted header and entry" \
        cmp "${WORK}/.nf.pre.norm" "${WORK}/.nf.post.stripped"
}

case_o() { # FR-004: temp file is a unique same-directory template, not TMPDIR
    local cfg shim_dir log real_mktemp logged
    cfg=$(fixture_copy case-o) || return 1
    shim_dir="${WORK}/case-o-bin"
    log="${shim_dir}/mktemp-templates.log"
    mkdir -p "${shim_dir}" || return 1
    # Capture the real mktemp path before the shim dir is prepended to PATH.
    real_mktemp="$(command -v mktemp)" || return 1
    # Shim: record the template the caller requests, then delegate to the
    # real mktemp so the registration itself still succeeds. The heredoc
    # values come from mktemp -d and command -v, so they cannot carry quotes.
    cat >"${shim_dir}/mktemp" <<SHIM
#!/usr/bin/env bash
printf '%s\n' "\$1" >>'${log}'
exec '${real_mktemp}' "\$@"
SHIM
    chmod +x "${shim_dir}/mktemp" || return 1
    HELPER_STATUS=0
    HELPER_STDOUT=""
    HELPER_STDERR=""
    HELPER_STDOUT="$(PATH="${shim_dir}:${PATH}" "${HELPER}" "${cfg}" tmp-bundle \
        2>"${WORK}/case-o.err")" || HELPER_STATUS=$?
    HELPER_STDERR="$(cat "${WORK}/case-o.err")"
    assert "o: helper exits 0" test "${HELPER_STATUS}" -eq 0
    assert "o: stdout token is exactly 'inserted'" test "${HELPER_STDOUT}" = "inserted"
    assert "o: entry lands inside policies:" assert_policy_entry "${cfg}" tmp-bundle
    logged="$(cat "${log}" 2>/dev/null)" || true
    assert "o: helper hands mktemp exactly one template" \
        test "$(grep -c . <<<"${logged}" || true)" -eq 1
    assert "o: template is the unique same-directory form" \
        test "${logged}" = "${cfg}.tmp.XXXXXX"
    assert "o: template directory is the config's directory (not TMPDIR)" \
        test "$(dirname "${logged}")" = "$(dirname "${cfg}")"
    assert "o: template basename extends the config name with .tmp.XXXXXX" \
        test "$(basename "${logged}")" = "$(basename "${cfg}").tmp.XXXXXX"
}

case_p() { # review A-2: present under policies: plus a stale copy elsewhere
    local cfg url
    cfg=$(fixture_dual case-p) || return 1
    cp "${cfg}" "${cfg}.pre" || return 1
    url='  - url: http://localhost:8765/policies/dual'
    assert "p: fixture carries the exact entry under both blocks" \
        test "$(count_exact "${cfg}" "${url}")" -eq 2
    run_helper "${cfg}" dual
    assert "p: helper exits 0" test "${HELPER_STATUS}" -eq 0
    assert "p: stdout token is exactly 'present'" test "${HELPER_STDOUT}" = "present"
    assert "p: file is byte-identical (stale copy kept, nothing added)" \
        cmp "${cfg}.pre" "${cfg}"
    assert "p: warning says the bundle is also present elsewhere" \
        contains "${HELPER_STDERR}" "also present"
    assert "p: warning names the stale copy's block" \
        contains "${HELPER_STDERR}" "under 'complypacks:'"
    assert "p: warning names the stale copy's line number" \
        line_matches "${HELPER_STDERR}" 'line [0-9]+'
}

case_q() { # contract: invalid usage exits 2 with no stdout token
    HELPER_STATUS=0
    HELPER_STDOUT="$("${HELPER}" 2>"${WORK}/.helper.err")" || HELPER_STATUS=$?
    HELPER_STDERR="$(cat "${WORK}/.helper.err")"
    assert "q: no arguments exits 2" test "${HELPER_STATUS}" -eq 2
    assert "q: no arguments writes no stdout token" test -z "${HELPER_STDOUT}"
    assert "q: usage error on stderr" contains "${HELPER_STDERR}" "usage:"
}

case_r() { # contract: missing config exits 1 with no stdout token
    run_helper "${WORK}/does-not-exist.yaml" some-bundle
    assert "r: missing config exits 1" test "${HELPER_STATUS}" -eq 1
    assert "r: missing config writes no stdout token" test -z "${HELPER_STDOUT}"
    assert "r: missing config error on stderr" contains "${HELPER_STDERR}" "not found"
}

case_negative_control() { # FR-005: the suite must catch the original regression
    local old new substring_cfg
    # Old logic on the shipped-order fixture: the case-(a) assertion must fail.
    old="${WORK}/nc-old-logic"
    cp "${SHIPPED_FIXTURE}" "${old}" || return 1
    old_buggy_register "${old}" legacy-bundle || return 1
    assert_not "FR-005: old ^targets:-anchored logic fails the case-(a) placement assertion" \
        assert_policy_entry "${old}" legacy-bundle
    assert "FR-005: old logic files the entry under complypacks: (the #749 defect)" \
        test "$(entry_block "${old}" legacy-bundle)" = "complypacks"
    # Old unanchored substring guard: foo is suppressed behind foo-bar.
    substring_cfg="${WORK}/nc-substring"
    cp "${SHIPPED_FIXTURE}" "${substring_cfg}" || return 1
    old_buggy_register "${substring_cfg}" foo-bar || return 1
    old_buggy_register "${substring_cfg}" foo || return 1
    assert "FR-005: old unanchored guard suppresses foo behind an existing foo-bar" \
        test "$(count_exact "${substring_cfg}" '  - url: http://localhost:8765/policies/foo')" -eq 0
    # The shipped helper passes the same assertions on the same fixture.
    new="${WORK}/nc-new-logic"
    cp "${SHIPPED_FIXTURE}" "${new}" || return 1
    run_helper "${new}" legacy-bundle
    assert "FR-005: shipped helper exits 0 on the same fixture" test "${HELPER_STATUS}" -eq 0
    assert "FR-005: shipped helper reports inserted" test "${HELPER_STDOUT}" = "inserted"
    assert "FR-005: shipped helper passes the case-(a) placement assertion" \
        assert_policy_entry "${new}" legacy-bundle
}

case_wiring() { # task 5.1: post-create.sh Step 4b delegates to the helper
    local region arms fail_arm step5
    assert "wiring: post-create.sh passes bash -n" bash -n "${POST_CREATE}"
    region="$(sed -n '/^# Step 4b:/,/^# Step 5:/p' "${POST_CREATE}")" || return 1
    assert "wiring: Step 4b region located in post-create.sh" test -n "${region}"
    assert_not "wiring: old caller-side grep -q policies guard absent" \
        contains "${region}" 'grep -q "http://localhost:8765/policies/'
    assert_not "wiring: no grep -q presence guard on policies/ URLs remains" \
        line_matches "${region}" 'grep[[:space:]]+-q.*policies/'
    assert_not "wiring: old ^targets:-anchored insertion branch absent" \
        contains "${region}" '^targets:'
    assert "wiring: helper register-bundle-policy.sh is invoked" \
        contains "${region}" 'register-bundle-policy.sh'
    # shellcheck disable=SC2016
    assert "wiring: helper stdout token is captured" contains "${region}" 'token="$('
    assert "wiring: inserted case arm present" \
        line_matches "${region}" '^[[:space:]]*inserted\)'
    arms="$(sed -n '/^[[:space:]]*inserted)/,/^[[:space:]]*present)/p' <<<"${region}")" || return 1
    assert "wiring: NEW_BUNDLES_ADDED=true set inside the inserted arm" \
        contains "${arms}" 'NEW_BUNDLES_ADDED=true'
    assert "wiring: NEW_BUNDLES_ADDED=true occurs exactly once in Step 4b" \
        test "$(printf '%s\n' "${region}" | grep -c 'NEW_BUNDLES_ADDED=true' || true)" -eq 1
    assert "wiring: SCRIPT_DIR= assignment resolves the helper's directory" \
        contains "${region}" 'SCRIPT_DIR='
    # shellcheck disable=SC2016
    assert "wiring: helper call is guarded by if ! token=\$(" \
        contains "${region}" 'if ! token="$('
    # shellcheck disable=SC2016
    assert "wiring: helper receives config file then bundle name" \
        contains "${region}" '"${CONFIG_FILE}" "${bundle_name}"'
    # shellcheck disable=SC2016
    fail_arm="$(sed -n '/if ! token="\$(/,/^[[:space:]]*else$/p' <<<"${region}")" || return 1
    assert "wiring: failure arm located in Step 4b" test -n "${fail_arm}"
    assert "wiring: failure arm emits WARNING: failed to register" \
        contains "${fail_arm}" 'WARNING: failed to register'
    assert_not "wiring: failure arm never exits (warn-and-continue under set -e)" \
        contains "${fail_arm}" 'exit'
    assert "wiring: misfiled) case arm present" \
        line_matches "${region}" '^[[:space:]]*misfiled\)'
    # shellcheck disable=SC2016
    assert "wiring: BUNDLE_COUNT incremented per processed bundle" \
        contains "${region}" 'BUNDLE_COUNT=$((BUNDLE_COUNT + 1))'
    # shellcheck disable=SC2016
    assert "wiring: inserted arm prints the Added-to-complytime.yaml message" \
        contains "${region}" 'Added ${bundle_name}'
    assert "wiring: present arm prints the already-in-complytime.yaml message" \
        contains "${region}" 'already in complytime.yaml'
    step5="$(sed -n '/^# Step 5:/,/^# Step 6:/p' "${POST_CREATE}")" || return 1
    assert "wiring: Step 5 region located in post-create.sh" test -n "${step5}"
    assert "wiring: NEW_BUNDLES_ADDED restart branch still present in Step 5" \
        contains "${step5}" 'NEW_BUNDLES_ADDED'
    assert "wiring: registry restart still pkills mock-oci-registry" \
        contains "${step5}" 'pkill mock-oci-registry'
}

run() { # run <label> <case-function>
    local label="$1" fn="$2" rc=0
    CASE_FAILED=0
    "${fn}" || rc=1
    if [[ "${rc}" -eq 0 && "${CASE_FAILED}" -eq 0 ]]; then
        pass "${label}"
    else
        fail "${label}"
    fi
}

run "a: shipped order (policies -> complypacks -> targets) inserts inside policies" case_a
run "b: complypacks before policies still inserts inside policies" case_b
run "c: policies last with no targets appends inside policies" case_c
run "d: policies: [] replaced in place with a valid block" case_d
run "e: missing policies key creates a block before targets" case_e
run "f: second run is an idempotent no-op (present)" case_f
run "g: foo is not suppressed by an existing foo-bar entry" case_g
run "h: pre-misfiled entry warns without duplicating (misfiled)" case_h
run "i: no targets and no policies appends a valid block at EOF" case_i
run "j: invalid bundle name fails without touching the file" case_j
run "k: file mode preserved across the atomic replace" case_k
run "l: failing mv aborts cleanly with no temp residue" case_l
run "m: scalar policies value rejected with file intact" case_m
run "n: targets before policies does not duplicate the policies: key" case_n
run "o: temp file uses a unique same-directory template (not TMPDIR)" case_o
run "p: present plus stale copy warns without rewriting" case_p
run "q: invalid usage exits non-zero without a stdout token" case_q
run "r: missing config exits non-zero without a stdout token" case_r
run "FR-005 negative control: old ^targets: logic fails this suite" case_negative_control
run "task 5.1 wiring: post-create.sh Step 4b delegates to the helper" case_wiring

echo
echo "post-create bundle-registration suite: ${PASSED} passed, ${FAILED} failed"
if [[ "${FAILED}" -ne 0 ]]; then
    exit 1
fi
