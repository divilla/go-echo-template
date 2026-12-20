#!/usr/bin/env bash
set -euo pipefail

coverage_file="${1:-coverage.txt}"

echo ""

expected="$(find internal -mindepth 2 -maxdepth 2 -type f -name 'service*.go' \
  ! -name '*_test.go' \
  ! -path 'internal/app/*' \
  ! -path 'internal/models/*' | sort)"

if [ -z "${expected}" ]; then
  echo "No module service files found under internal/" >&2
  exit 1
fi

go tool cover -func="${coverage_file}" | EXPECTED_SERVICES="${expected}" awk '
  BEGIN {
    n = split(ENVIRON["EXPECTED_SERVICES"], list, "\n")
    for (i = 1; i <= n; i++) {
      if (list[i] != "") { wanted[list[i]] = 1 }
    }
  }
  /\/internal\/(app|models)\// { next }
  /\/internal\/[^/]+\/service[^/]*\.go:/ {
    file = $1
    sub(/:[0-9]+:$/, "", file)
    sub(/^.*\/internal\//, "internal/", file)
    seen[file] = 1
    print
    if ($NF != "100.0%") { fail = 1 }
  }
  END {
    for (file in wanted) {
      if (!seen[file]) {
        print "Missing test coverage for " file > "/dev/stderr"
        fail = 1
      }
    }
    if (fail) {
      print "Service coverage must be 100.0%" > "/dev/stderr"
      exit 1
    }
  }
'
