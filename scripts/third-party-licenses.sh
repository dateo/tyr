#!/bin/sh
# Copyright (c) 2026 dateo GmbH
#
# Project: Tyr
# Created: 2026-12-03
# Updated: 2026-12-03
#
# This Source Code Form is subject to the terms of the Mozilla Public
# License, v. 2.0. If a copy of the MPL was not distributed with this
# file, You can obtain one at https://mozilla.org/MPL/2.0/.
#
# SPDX-License-Identifier: MPL-2.0

# Writes the licence texts (LICENSE, COPYING, NOTICE files) of every
# third-party Go module linked into the tyr binary to DIR, one folder per
# module path, and the Go standard library's licence as DIR/go/LICENSE.
# The release archives carry them as third-party-licenses/ (.goreleaser.yaml),
# because the static binary contains code under MIT, BSD-3-Clause and
# Apache-2.0, whose texts must ship with it.
#
#   third-party-licenses.sh DIR
#
# go-licenses fails on a dependency whose licence it cannot identify or that
# requires shipping source code; then the release stops here.
set -eu

[ $# -eq 1 ] || { echo "usage: $0 DIR" >&2; exit 2; }
dir=$1
cd "$(git rev-parse --show-toplevel)"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Built for the host, then run against the Linux build the release ships.
GOBIN=$tmp go install github.com/google/go-licenses/v2@v2.0.1
rm -rf "$dir"
mkdir -p "$(dirname "$dir")"
GOOS=linux CGO_ENABLED=0 "$tmp/go-licenses" save ./cmd/tyr \
	--ignore github.com/dateo/tyr --save_path "$dir" 2>"$tmp/log" || {
	cat "$tmp/log" >&2
	exit 1
}
mkdir -p "$dir/go"
cp "$(go env GOROOT)/LICENSE" "$dir/go/LICENSE"
echo "third-party licence texts: $(find "$dir" -type f | wc -l) files in $dir"
