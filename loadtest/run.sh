#!/bin/sh

set -u

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repo_root=$(CDPATH= cd -- "$script_dir/.." && pwd)
results_dir="$script_dir/results"
timestamp=$(date '+%Y%m%d-%H%M%S')
result_file="$results_dir/loadtest-$timestamp.log"
status_file=$(mktemp "${TMPDIR:-/tmp}/goblog-loadtest-status.XXXXXX")

cleanup() {
  rm -f "$status_file"
}

trap cleanup 0
trap 'exit 130' INT
trap 'exit 143' HUP TERM

mkdir -p "$results_dir"
cd "$repo_root"

printf 'Load-test output will be saved to %s\n' "$result_file"

(
  printf 'loadtest_started_at=%s\n' "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
  docker compose -f loadtest/compose.yaml up \
    --build \
    --abort-on-container-exit \
    --exit-code-from loadtest \
    loadtest
  compose_status=$?
  printf 'loadtest_exit_code=%d\n' "$compose_status"
  printf '%d\n' "$compose_status" >"$status_file"
) 2>&1 | tee "$result_file"
tee_status=$?

if [ "$tee_status" -ne 0 ]; then
  printf 'Failed to write load-test output to %s\n' "$result_file" >&2
  exit "$tee_status"
fi

if [ ! -s "$status_file" ]; then
  printf 'Load-test process ended without an exit status\n' >&2
  exit 1
fi

compose_status=$(cat "$status_file")
printf 'Load-test output saved to %s\n' "$result_file"
exit "$compose_status"
