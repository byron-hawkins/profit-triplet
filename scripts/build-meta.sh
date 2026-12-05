#!/bin/bash

here="$(dirname ${BASH_SOURCE[0]})"

cd "$here/../meta"

go build -o main .

