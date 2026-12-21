#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Offline control-filter acceptance using real Ampel and Conftest engines.
# Snappy's network collection is replaced with a deterministic attestation.
#
# Build complyctl and mock-oci-registry with `make build`. On Linux, run:
# PROVIDERS_BIN_DIR=/path/to/bin bash tests/cross-repo/control_filter_test.sh
# Ampel 1.4.2+, Conftest 0.68.2, jq, and curl must be on PATH.

set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
host_bin=${COMPLYCTL_BIN_DIR:-"$root/bin"}
provider_bin=${PROVIDERS_BIN_DIR:?set PROVIDERS_BIN_DIR to the verified provider builds}
ampel_bin=$(command -v ampel)
conftest_bin=$(command -v conftest)
port=${GEMARA_SERVICE_PORT:-0}
work=$(mktemp -d)
registry_pid=
trap 'if [[ -n "$registry_pid" ]]; then kill "$registry_pid" 2>/dev/null || true; fi; rm -rf "$work"' EXIT

export HOME="$work/home"
export XDG_CACHE_HOME="$work/cache"
export XDG_DATA_HOME="$work/data"
export COMPLYTIME_SYSTEM_PROVIDER_DIR="$work/no-system-providers"
export SCOPE_TRACE="$work/engine-trace"
export ENGINE_CALLS="$work/engine-calls"
export REAL_AMPEL="$ampel_bin" REAL_CONFTEST="$conftest_bin"
unset GITHUB_TOKEN GITLAB_TOKEN

workspace="$work/workspace"
bundles="$work/bundles"
granular="$workspace/.complytime/ampel/granular-policies"
providers="$XDG_DATA_HOME/complytime/providers"
mkdir -p "$HOME" "$work/tools" "$providers" "$granular" "$bundles/ampel-scope" "$bundles/opa-scope"
cp "$provider_bin/complyctl-provider-ampel" "$provider_bin/complyctl-provider-opa" "$providers/"
cp "$root/tests/cross-repo/testdata/test-deployment-bad.yaml" "$workspace/input.yaml"

cat > "$work/tools/snappy" <<'EOF'
#!/bin/sh
test "$1" = snap || exit 1
cat <<'JSON'
{"_type":"https://in-toto.io/Statement/v1","subject":[{"name":"fixture","digest":{"sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}],"predicateType":"http://github.com/carabiner-dev/snappy/specs/github/branch-rules.yaml","predicate":{"values":[{"type":"non_fast_forward"}]}}
JSON
EOF
cat > "$work/tools/ampel" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ $1 == verify ]]; then
    printf 'ampel\n' >> "$ENGINE_CALLS"
    arguments=("$@")
    for ((i=0; i<${#arguments[@]}; i++)); do
        if [[ ${arguments[i]} == -p ]]; then
            jq -er '.policies[].id' "${arguments[i+1]}" >> "$SCOPE_TRACE"
        fi
    done
fi
exec "$REAL_AMPEL" "$@"
EOF
cat > "$work/tools/conftest" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ $1 == test ]]; then
    printf 'conftest\n' >> "$ENGINE_CALLS"
    arguments=("$@")
    for ((i=0; i<${#arguments[@]}; i++)); do
        if [[ ${arguments[i]} == --namespace ]]; then
            printf '%s\n' "${arguments[i+1]}" >> "$SCOPE_TRACE"
        fi
    done
fi
exec "$REAL_CONFTEST" "$@"
EOF
chmod +x "$work/tools/"*
export PATH="$work/tools:$PATH"

fixture="$root/cmd/mock-oci-registry/testdata"
granular_fixture="$root/tests/cross-repo/testdata/granular-policies/block-force-push.json"
cp "$granular_fixture" "$granular/first.json"
jq '.id = "require-review" | .meta.controls[0].id = "review-required"' \
    "$granular_fixture" > "$granular/second.json"

write_scope_policy() {
    local evaluator=$1 catalog=$2 policy=$3
    shift 3
    local dir="$bundles/$evaluator-scope" control requirement
    cp "$fixture/$policy" "$dir/policy.yaml"
    while [[ $# -gt 0 ]]; do
        control=$1 requirement=$2
        shift 2
        printf '    - id: %s\n      title: %s\n      assessment-requirements:\n          - id: %s\n            text: Fixture requirement\n            applicability: [all]\n' \
            "$control" "$control" "$requirement" >> "$dir/extra-controls"
        printf '        - id: %s\n          requirement-id: %s\n' "$requirement" "$requirement" \
            >> "$dir/policy.yaml"
    done
    awk -v extra="$dir/extra-controls" '
        function append_controls(  line) {
            while ((getline line < extra) > 0) print line
            close(extra)
        }
        /^controls:/ { controls = 1; print; next }
        controls && /^[^[:space:]]/ { append_controls(); controls = 0 }
        { print }
        END { if (controls) append_controls() }
    ' "$fixture/$catalog" > "$dir/catalog.yaml"
}
write_scope_policy ampel test-branch-protection-catalog.yaml test-branch-protection-policy.yaml \
    review-required require-review ampel-unmapped ampel-missing
write_scope_policy opa test-opa-catalog.yaml test-opa-policy.yaml opa-unmapped opa-missing

GEMARA_SERVICE_PORT="$port" MOCK_REGISTRY_CONTENT_DIR="$bundles" "$host_bin/mock-oci-registry" \
    > "$work/registry.log" 2>&1 &
registry_pid=$!
registry=''
for ((attempt=0; attempt<30; attempt++)); do
    if ! kill -0 "$registry_pid" 2>/dev/null; then
        cat "$work/registry.log" >&2
        echo "Mock registry exited before becoming ready" >&2
        exit 1
    fi
    registry=$(sed -n 's/.*mock-oci-registry listening on \(http:\/\/localhost:[0-9][0-9]*\).*/\1/p' "$work/registry.log")
    if [[ -n $registry ]] && curl -fsS "$registry/v2/" >/dev/null 2>&1 &&
        kill -0 "$registry_pid" 2>/dev/null; then
        break
    fi
    sleep 0.2
done
if [[ -z $registry ]] || ! curl -fsS "$registry/v2/" >/dev/null || ! kill -0 "$registry_pid" 2>/dev/null; then
    cat "$work/registry.log" >&2
    echo "Mock registry did not become ready" >&2
    exit 1
fi

cat > "$workspace/.complytime/complytime.yaml" <<EOF
policies:
  - url: $registry/policies/ampel-scope:latest
    id: ampel-scope
  - url: $registry/policies/opa-scope:latest
    id: opa-scope
complypacks:
  - url: $registry/complypacks/test-opa-complypack:latest
    id: opa-complypack
targets:
  - id: ampel-target
    policies: [ampel-scope]
    variables:
      url: https://github.com/example/fixture
      specs: builtin:github/branch-rules.yaml
  - id: opa-target
    policies: [opa-scope]
    variables:
      input_path: input.yaml
EOF

run_complyctl() {
    (cd "$work" && "$host_bin/complyctl" --workspace "$workspace" "$@")
}
run_complyctl get

scan() {
    local target=$1 controls=$2 checks=$3
    shift 3
    : > "$SCOPE_TRACE"
    : > "$ENGINE_CALLS"
    local output log actual
    output=$(run_complyctl scan "$target" --log-format json "$@") || { printf '%s\n' "$output"; return 1; }
    log=$(sed -n 's/^Evaluation log written: \(.*\) \[target: .*\]$/\1/p' <<< "$output")
    actual=$(jq -er '[.evaluations[].control["entry-id"]] | sort | join(",")' "$log")
    [[ "$actual" == "$controls" ]] || { echo "$target: expected controls $controls, got $actual"; return 1; }
    actual=$(sort "$SCOPE_TRACE" | paste -sd, -)
    [[ "$actual" == "$checks" ]] || { echo "$target: expected engine checks $checks, got $actual"; return 1; }
    [[ $(wc -l < "$ENGINE_CALLS") -eq 1 ]]
    local exclude='' control
    while [[ $# -gt 0 ]]; do
        if [[ $1 == --exclude-control ]]; then
            exclude=$2
            shift
        fi
        shift
    done
    if [[ -n $exclude ]]; then
        IFS=, read -r -a excluded_ids <<< "$exclude"
        for control in "${excluded_ids[@]}"; do
            jq -e --arg id "$control" \
                'any(.evaluations[]; .control["entry-id"] == $id and .result == "Not Run" and
                     (.message | contains("excluded")))' "$log" >/dev/null
        done
    fi
    [[ $(dirname -- "$log") == "$workspace/.complytime/scan" ]] || return 1
    rm -- "$log"
    printf 'PASS %s: %s\n' "$target" "$controls"
}

no_match() {
    local target=$1 control=$2 message=$3 output
    : > "$SCOPE_TRACE"
    : > "$ENGINE_CALLS"
    if output=$(run_complyctl scan "$target" --include-control "$control" 2>&1); then
        printf 'Expected zero-match failure for %s: %s\n' "$target" "$output"
        return 1
    fi
    if ! grep -Fq "$message" <<< "$output" ||
        grep -Fq 'Evaluation log written:' <<< "$output" ||
        [[ -s "$ENGINE_CALLS" ]]; then
        printf 'Incorrect zero-match behavior for %s:\n%s\n' "$target" "$output" >&2
        return 1
    fi
    printf 'PASS %s: zero matches did not invoke the engine or write a report\n' "$target"
}

scan ampel-target force-push-protection,review-required block-force-push,require-review
scan ampel-target ampel-unmapped,force-push-protection,review-required require-review \
    --exclude-control force-push-protection,ampel-unmapped
scan ampel-target review-required require-review --include-control review-required,ampel-unmapped
no_match ampel-target ampel-unmapped 'no granular policies matched'
scan ampel-target force-push-protection,review-required block-force-push,require-review

scan opa-target container-resource-limits,container-run-as-nonroot kubernetes.resource_limits,kubernetes.run_as_nonroot
scan opa-target container-resource-limits,container-run-as-nonroot,opa-unmapped kubernetes.resource_limits \
    --exclude-control container-run-as-nonroot,opa-unmapped
scan opa-target container-resource-limits kubernetes.resource_limits --include-control container-resource-limits,opa-unmapped
no_match opa-target opa-unmapped 'no selected assessments'
scan opa-target container-resource-limits,container-run-as-nonroot kubernetes.resource_limits,kubernetes.run_as_nonroot
