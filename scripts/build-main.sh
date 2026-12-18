#!/bin/bash

here="$(dirname ${BASH_SOURCE[0]})"

cd "$here/../"

go build -o bin/ cmd/profit-triplet/main.go
meta/main lint -o bin/internal.json ./internal/...
meta/main build ./internal/...
