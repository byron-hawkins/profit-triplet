#!/bin/bash

here="$(dirname ${BASH_SOURCE[0]})"

cd "$here/../"

unset lint
unset build
while getopts "lb" o
do
  case "$o" in
    l) lint="true";;
    b) build="true";;
  esac
done
shift $(( $OPTIND-1 ))


# go build -o bin/ cmd/profit-triplet/rest/main.go ./cmd/profit-triplet/rest/...
go build -o bin/ ./cmd/profit-triplet/rest
[ ! -z "$lint" ] && meta/main lint -o bin/internal.json ./cmd/profit-triplet/rest/... ./internal/...
[ ! -z "$build" ] && meta/main build ./cmd/profit-triplet/rest/... ./internal/...
