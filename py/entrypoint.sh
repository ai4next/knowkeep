#!/bin/bash
# entrypoint.sh — KnowKeep Python AI worker entrypoint
# Connects to NATS and processes atom.ingested events via the AI pipeline.

set -euo pipefail

echo "Starting KnowKeep AI worker..."
exec python -m knowkeep.ai.worker