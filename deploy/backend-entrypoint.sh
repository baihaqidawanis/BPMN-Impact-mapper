#!/bin/sh
# Translates environment variables into mapper-server flags. Extra container
# arguments are appended, so any flag can still be overridden explicitly.
set -eu

set -- \
  --addr "0.0.0.0:8080" \
  --data-dir "${MAPPER_DATA_DIR:-/data}" \
  --allow-local-repos="${MAPPER_ALLOW_LOCAL_REPOS:-false}" \
  --max-archive-mb "${MAPPER_MAX_ARCHIVE_MB:-200}" \
  --max-extracted-mb "${MAPPER_MAX_EXTRACTED_MB:-1024}" \
  --analysis-timeout "${MAPPER_ANALYSIS_TIMEOUT:-10m}" \
  --tau-context "${MAPPER_TAU_CONTEXT:-on}" \
  "$@"

if [ -n "${MAPPER_REPOSITORY_ROOTS:-}" ]; then
  set -- "$@" --repository-roots "$MAPPER_REPOSITORY_ROOTS"
fi

# Planning agents are optional: without AGENT_MODEL the mapper still runs
# parsing, diff and retrieval, and the Planning panel reports "not enabled".
if [ -n "${AGENT_MODEL:-}" ]; then
  set -- "$@" \
    --agent-model "$AGENT_MODEL" \
    --agent-url "${AGENT_URL:-http://host.docker.internal:11434}" \
    --agent-context "${AGENT_CONTEXT:-32768}" \
    --agent-output "${AGENT_OUTPUT:-6144}" \
    --agent-profile "${AGENT_PROFILE:-coding}" \
    --agent-seed "${AGENT_SEED:--1}" \
    --pattern-rules "${PATTERN_RULES:-on}" \
    --agent-strategy "${AGENT_STRATEGY:-standard}" \
    --agent-parallel "${AGENT_PARALLEL:-1}"
  if [ "${AGENT_REVIEW_JSON:-true}" = "true" ]; then
    set -- "$@" --agent-review-json
  fi
fi

exec /usr/local/bin/mapper-server "$@"
