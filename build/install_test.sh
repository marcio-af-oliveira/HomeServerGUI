#!/usr/bin/env bash
#
# Regression test for build/install.sh.
#
# Bug (fixed 2026-12): log_warn printed to stdout, so the warning captured by
# `version=$(get_latest_version)` corrupted the version string and broke the
# release download URL ("bad range in URL"). All log helpers must write to
# stderr; functions return their values on stdout only.
#
# Run: bash build/install_test.sh
set -euo pipefail
cd "$(dirname "$0")"

fails=0

# Source the script with the trailing `main "$@"` invocation stripped, so we
# can unit-test its functions without installing anything.
# shellcheck disable=SC1091
source <(sed '/^main "\$@"$/d' install.sh)

# 1. Force the GitHub API call to fail so the fallback path (the one that
#    logs a warning) runs deterministically, independent of network access
#    or rate limits. The returned version must still be a single clean tag —
#    not warning text captured from stdout.
GITHUB_API="http://127.0.0.1:9"
out=$(get_latest_version 2>/dev/null || true)
if [[ "$out" != "v1.0.0" ]]; then
    echo "FAIL: fallback get_latest_version = [${out}], want [v1.0.0]" >&2
    fails=1
else
    echo "PASS: fallback get_latest_version -> ${out}"
fi

# 2. The version must survive being embedded in a download URL without
#    characters that break curl (whitespace, brackets, newlines).
url="https://github.com/marcio-af-oliveira/HomeServerGUI/releases/download/${out}/homeserver-ui-linux-arm64"
if [[ "$url" =~ [[:space:]] || "$url" == *"["* || "$url" == *"]"* ]]; then
    echo "FAIL: download URL contains characters that break curl: ${url}" >&2
    fails=1
else
    echo "PASS: download URL is well-formed"
fi

# 3. Guard the exact failure mode: no embedded newlines, no empty value.
if [[ -z "$out" || "$out" == *$'\n'* ]]; then
    echo "FAIL: version contains newlines or is empty: [${out}]" >&2
    fails=1
else
    echo "PASS: version is a single clean line"
fi

if [[ "$fails" -ne 0 ]]; then
    echo "install_test.sh: FAILED" >&2
    exit 1
fi
echo "install_test.sh: all checks passed"