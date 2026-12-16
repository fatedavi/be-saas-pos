#!/usr/bin/env bash
# Creates go.mod / go.sum with dependency versions pinned to work with
# the Go version in devbox.json (go 1.25). Run once after copying the skeleton.
#
# Usage: ./scripts/init-module.sh [module-path]   (default: github.com/fatedavi/be-saas-pos)
set -euo pipefail

MODULE="${1:-github.com/fatedavi/be-saas-pos}"

if [ -f go.mod ]; then
  echo "go.mod already exists, skipping."
  exit 0
fi

go mod init "$MODULE"
go mod edit -go=1.25.4

go get \
  go.elastic.co/apm/module/apmhttp/v2@v2.7.2 \
  github.com/joho/godotenv@v1.5.1 \
  github.com/lib/pq@v1.10.9 \
  gopkg.in/natefinch/lumberjack.v2@v2.2.1 \
  go.uber.org/mock@v0.6.0 \
  golang.org/x/net@v0.49.0 \
  golang.org/x/sys@v0.41.0 \
  golang.org/x/text@v0.34.0

go mod tidy
echo "go.mod ready: $(head -1 go.mod)"
