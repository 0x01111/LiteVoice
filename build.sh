#!/bin/sh
set -eu
cd "$(dirname "$0")/assistant"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags="-s -w" -o ../xya-ai .
wc -c ../xya-ai
