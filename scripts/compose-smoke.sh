#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
export RINHA_DATA_DIR="${RINHA_DATA_DIR:-$PWD/data}"
export RINHA_PORT="${RINHA_PORT:-9999}"
compose=(docker compose -p "rinha-smoke-$$")

for file in normalization.json mcc_risk.json references.json.gz example-payloads.json; do
  test -s "$RINHA_DATA_DIR/$file" || { echo "Missing fixture: $RINHA_DATA_DIR/$file" >&2; exit 1; }
done
python3 - "$RINHA_DATA_DIR/example-payloads.json" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as file:
    examples = json.load(file)
if not isinstance(examples, list) or len(examples) != 50:
    raise SystemExit("Expected the 50 official example transactions")
PY

cleanup() {
  local result=$?
  trap - EXIT
  if (( result != 0 )); then
    "${compose[@]}" ps -a || true
    "${compose[@]}" logs --no-color --tail 100 || true
  fi
  "${compose[@]}" down --remove-orphans || true
  exit "$result"
}
trap cleanup EXIT
"${compose[@]}" up --build -d

for service in api-a api-b gateway; do
  case "$service" in
    api-*) expected="450000000 157286400" ;;
    gateway) expected="100000000 33554432" ;;
  esac
  id=$("${compose[@]}" ps -q "$service")
  actual=$(docker inspect --format '{{.HostConfig.NanoCpus}} {{.HostConfig.Memory}}' "$id")
  if [[ "$actual" != "$expected" ]]; then
    echo "Unexpected CPU and memory limits for $service: $actual (expected $expected)" >&2
    exit 1
  fi
  echo "$service limits verified: $actual (nanocpus, bytes)"
done

deadline=$(( SECONDS + 120 ))
for service in api-a api-b; do
  until "${compose[@]}" exec -T gateway wget -q -T 2 -O /dev/null "http://$service:8080/ready"; do
    if (( SECONDS >= deadline )); then
      echo "$service did not become ready" >&2
      exit 1
    fi
    sleep 2
  done
  echo "$service is ready"
done

curl --fail --silent --show-error --max-time 5 "http://127.0.0.1:$RINHA_PORT/ready"
echo
python3 scripts/bench.py "$RINHA_DATA_DIR/example-payloads.json" --port "$RINHA_PORT" --rounds 1

for service in api-a api-b gateway; do
  id=$("${compose[@]}" ps -q "$service")
  status=$(docker inspect --format '{{.State.Status}} {{.State.OOMKilled}} {{.RestartCount}}' "$id")
  [[ "$status" == "running false 0" ]] || { echo "$service ended in: $status" >&2; exit 1; }
done
