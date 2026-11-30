#!/usr/bin/env bash
set -euo pipefail
: "${CCLOW_APP_KEY:?set CCLOW_APP_KEY}"
command -v jq >/dev/null || { echo 'jq is required' >&2; exit 1; }
base="${CCLOW_URL:-http://127.0.0.1:8080}"
binding="${CCLOW_BINDING_ID:-web}"
request="smoke-$(date +%s)-$RANDOM"
# Headers are passed through stdin so the key is not exposed in curl argv.
api() {
  local method="$1" path="$2" key="$3" data="${4:-}"
  local args=(-fsS -X "$method" "$base$path" -H 'Content-Type: application/json' -H "Idempotency-Key: $key" -H @-)
  if [[ -n "$data" ]]; then args+=(--data-binary "$data"); fi
  printf 'Authorization: Bearer %s\n' "$CCLOW_APP_KEY" | curl "${args[@]}"
}
conversation="$(api POST /v1/conversations "$request-conv" "$(jq -nc --arg b "$binding" '{binding_id:$b}')" | jq -er .id)"
input="$(jq -nc --arg id "$request-input" '{source_request_id:$id,input:{content:[{type:"text",text:"请回复：服务已连接"}]}}')"
run="$(api POST "/v1/conversations/$conversation/runs" "$request-run" "$input" | jq -er .id)"
duplicate="$(api POST "/v1/conversations/$conversation/runs" "$request-run" "$input" | jq -er .id)"
[[ "$run" == "$duplicate" ]] || { echo 'idempotency failed' >&2; exit 1; }
for ((attempt=0; attempt<180; attempt++)); do
  result="$(api GET "/v1/runs/$run" '')"
  status="$(jq -r .status <<<"$result")"
  case "$status" in
    succeeded) api GET "/v1/conversations/$conversation/snapshot" '' | jq .; exit 0 ;;
    failed|canceled) jq . <<<"$result"; exit 1 ;;
  esac
  sleep 1
done
echo "Timed out waiting for run $run (it may still be executing)" >&2
exit 1
