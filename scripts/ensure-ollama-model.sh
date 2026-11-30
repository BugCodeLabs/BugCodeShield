#!/usr/bin/env bash
# Skip ollama pull when the model is already installed. Pull only if missing.
set -euo pipefail

MODEL="${OLLAMA_MODEL:-mistral:latest}"
HOST="${OLLAMA_HOST:-${OLLAMA_BASE_URL:-http://127.0.0.1:11434}}"
HOST="${HOST%/}"
HOST="${HOST%/v1}"

has_model() {
  local json
  json="$(curl -sf --max-time 5 "$HOST/api/tags" 2>/dev/null || true)"
  if [[ -z "$json" ]]; then
    return 1
  fi
  MODEL="$MODEL" python3 - "$json" <<'PY'
import json, os, sys
model = os.environ["MODEL"].strip()
base = model.split(":", 1)[0]
try:
    names = [str(item.get("name") or "") for item in json.loads(sys.argv[1]).get("models") or []]
except Exception:
    sys.exit(1)
for name in names:
    if name == model or name == base or name.startswith(base + ":"):
        sys.exit(0)
sys.exit(1)
PY
}

if ! curl -sf --max-time 3 "$HOST/api/tags" >/dev/null; then
  echo "Ollama is not reachable at $HOST"
  exit 2
fi

if has_model; then
  echo "skip pull: $MODEL is already installed on $HOST"
  exit 0
fi

echo "model $MODEL is missing on $HOST; pulling once"
if command -v ollama >/dev/null 2>&1; then
  OLLAMA_HOST="$HOST" ollama pull "$MODEL"
  exit 0
fi

echo "Install the ollama CLI or run: ollama pull $MODEL"
exit 1
