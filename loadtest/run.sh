#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
RESULTS_ROOT="${ROOT_DIR}/results"
TIMESTAMP=$(date +%Y%m%d-%H%M%S)
RUN_DIR="${RESULTS_ROOT}/${TIMESTAMP}"
TARGET_DIR="${RUN_DIR}/targets"
REPORT_DIR="${RUN_DIR}/reports"
METRICS_DIR="${RUN_DIR}/metrics"
TMP_DIR="${RUN_DIR}/tmp"

mkdir -p "${TARGET_DIR}" "${REPORT_DIR}" "${METRICS_DIR}" "${TMP_DIR}"

VEGETA=${VEGETA:-vegeta}
SERVER_URL=${SERVER_URL:-http://localhost:8080}

POST_RATE=${POST_RATE:-60}
POST_DURATION=${POST_DURATION:-30s}
GET_RATE=${GET_RATE:-150}
GET_DURATION=${GET_DURATION:-30s}
STATS_RATE=${STATS_RATE:-80}
STATS_DURATION=${STATS_DURATION:-30s}

check_binary() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "[ERROR] Required command '$1' not found in PATH" >&2
    exit 1
  fi
}

check_binary "${VEGETA}"
check_binary "curl"
check_binary "jq"
check_binary "base64"

log() {
  echo "[$(date +%H:%M:%S)] $*"
}

seed_redirect_targets() {
  local seed_file="$1"
  log "Seeding short URLs for redirect tests"
  >"${seed_file}"
  local urls=(
    "https://example.com/seed1"
    "https://example.com/seed2"
    "https://example.com/seed3"
  )

  for url in "${urls[@]}"; do
    local response
    response=$(curl -sS -X POST \
      -H 'Content-Type: application/json' \
      -d "{\"url\":\"${url}\"}" \
      "${SERVER_URL}/shorten")

    local short
    short=$(jq -r '.short' <<<"${response}")
    if [[ -z "${short}" || "${short}" == "null" ]]; then
      echo "[ERROR] Unable to seed URL '${url}'. Response: ${response}" >&2
      exit 1
    fi

    echo "GET ${short}" >>"${seed_file}"
  done
}

write_post_targets() {
  local file="$1"
  log "Writing POST targets (JSON format) -> ${file}"

  local urls=(
    "https://google.com"
    "https://github.com"
    "https://golang.org"
  )

  >"${file}"
  for target_url in "${urls[@]}"; do
    local b64
    b64=$(printf '{"url":"%s"}' "${target_url}" | base64 | tr -d '\n')
    printf '{"method":"POST","url":"%s/shorten","header":{"Content-Type":["application/json"]},"body":"%s"}\n' \
      "${SERVER_URL}" "${b64}" >>"${file}"
  done
}

write_stats_targets() {
  local file="$1"
  local codes_file="$2"
  log "Writing stats targets -> ${file}"
  >"${file}"
  while read -r line; do
    local code
    code=$(cut -d' ' -f2 <<<"${line}")
    echo "GET ${SERVER_URL}/stats/${code##*/}" >>"${file}"
  done <"${codes_file}"
}

run_attack() {
  local name="$1"
  local targets="$2"
  local rate="$3"
  local duration="$4"
  local format="${5:-http}"

  local metrics="${METRICS_DIR}/${name}.bin"
  local report_txt="${REPORT_DIR}/${name}.txt"
  local report_json="${REPORT_DIR}/${name}.json"

  log "Running scenario '${name}' (rate=${rate}, duration=${duration}, format=${format})"
  local format_args=()
  if [[ "${format}" != "http" ]]; then
    format_args=(-format="${format}")
  fi
  "${VEGETA}" attack \
    "${format_args[@]}" \
    -targets="${targets}" \
    -rate="${rate}" \
    -duration="${duration}" \
    -output="${metrics}"

  "${VEGETA}" report -type=text "${metrics}" >"${report_txt}"
  "${VEGETA}" report -type=json "${metrics}" >"${report_json}"
  log "Results saved -> ${report_txt}"
}

MAIN_POST_TARGETS="${TARGET_DIR}/post.http"
MAIN_GET_TARGETS="${TARGET_DIR}/redirect.http"
MAIN_STATS_TARGETS="${TARGET_DIR}/stats.http"

write_post_targets "${MAIN_POST_TARGETS}"
seed_redirect_targets "${MAIN_GET_TARGETS}"
write_stats_targets "${MAIN_STATS_TARGETS}" "${MAIN_GET_TARGETS}"

run_attack "post_writes" "${MAIN_POST_TARGETS}" "${POST_RATE}" "${POST_DURATION}" "json"
run_attack "redirect_reads" "${MAIN_GET_TARGETS}" "${GET_RATE}" "${GET_DURATION}"
run_attack "stats_reads" "${MAIN_STATS_TARGETS}" "${STATS_RATE}" "${STATS_DURATION}"

log "All scenarios complete. Consolidated results in ${RUN_DIR}"
