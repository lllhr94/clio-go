#!/bin/sh
set -eu
export CLIO_BRAIN_DATA_DIR="${CLIO_BRAIN_DATA_DIR:-/var/lib/clio-brain}"
exec /opt/node/current/bin/node /opt/clio-brain/current/brain/src/cli.ts "$@"
