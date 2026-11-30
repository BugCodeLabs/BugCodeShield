#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [[ ! -f .env ]]; then
  echo ".env is missing. Run ./scripts/setup.sh first."
  exit 1
fi

set -a
# shellcheck disable=SC1091
source .env
set +a
export OLLAMA_MODEL="${OLLAMA_MODEL:-mistral:latest}"

set +e
./scripts/ensure-ollama-model.sh
ollama_status=$?
set -e
if [[ "$ollama_status" -eq 0 ]]; then
  export AGENT_OLLAMA_URL="http://host.docker.internal:11436"
  echo "Using the Ollama already installed on this PC (skip download)."
  docker compose up -d
elif [[ "$ollama_status" -eq 2 ]]; then
  export AGENT_OLLAMA_URL="http://ollama:11434"
  echo "No host Ollama found. Starting embedded Ollama; it will pull the model only if it is missing."
  docker compose --profile embedded-ollama up -d
else
  echo "Could not ensure ${OLLAMA_MODEL} is available."
  exit 1
fi
docker compose ps
echo
echo "Frontend:              http://localhost:3000"
echo "API live:              http://localhost:3001/health/live"
echo "API ready:             http://localhost:3001/health/ready"
echo "RabbitMQ management:   http://localhost:15672"
echo "MinIO console:         http://localhost:9001"
echo "SonarQube:             http://localhost:9002"
echo "Agent:                 http://localhost:8088/health"
