#!/usr/bin/env bash
# Post-deploy smoke test against the public URL.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
URL="${APP_URL:-$(terraform -chdir="$ROOT/terraform" output -raw app_url)}"
MSG="${1:-Kaspi: ваша карта заблокирована. Срочно перейдите kaspi-help.top и сообщите код из SMS}"

echo "→ health"; curl -fsS "$URL/v1/health"; echo
echo "→ check"
RES=$(curl -fsS -X POST "$URL/v1/check" -H 'content-type: application/json' -d "$(jq -n --arg t "$MSG" '{text:$t}')")
jq '{id, cached, verdict: .result.verdict, risk: .result.risk, category: .result.category,
     mode: .result.mode, note: .result.note, explanation: .result.explanation, latency_ms: .result.latency_ms}' <<<"$RES"
[[ "$(jq -r .result.mode <<<"$RES")" == "hybrid" ]] || echo "WARNING: rules-only mode — is the Gemini key set? (./scripts/set-secrets.sh)"
echo "→ stats"; curl -fsS "$URL/v1/stats"; echo
