#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if ! command -v docker >/dev/null 2>&1; then
  echo "Docker is required. Install Docker Engine and retry."
  exit 1
fi

if ! command -v openssl >/dev/null 2>&1; then
  echo "openssl is required to generate secrets."
  exit 1
fi

if ! docker compose version >/dev/null 2>&1; then
  echo "Docker Compose v2 is required (docker compose)."
  exit 1
fi

created=0
if [[ ! -f .env ]]; then
  created=1
  cp .env.example .env
  gen() { openssl rand -hex 16; }
  sed -i "s/change-me-postgres/$(gen)/" .env
  sed -i "s/change-me-redis/$(gen)/" .env
  sed -i "s/change-me-rabbitmq/$(gen)/" .env
  sed -i "s/change-me-minio-password/$(gen)/" .env
  echo "Created .env with generated passwords."
else
  echo ".env already exists; only missing or placeholder secrets are replaced."
fi

chmod 600 .env

env_value() {
  sed -n "s/^$1=//p" .env | tail -n 1
}

# Set KEY to VALUE when it is missing, empty, or still the public value from
# .env.example. Real secrets are never touched. Returns 1 when nothing changed.
ensure_secret() {
  local key="$1" placeholder="$2" value="$3" current
  current="$(env_value "$key")"
  if [[ -n "$current" && "$current" != "$placeholder" ]]; then
    return 1
  fi
  sed -i "/^${key}=/d" .env
  # A hand-edited file may not end in a newline.
  [[ -z "$(tail -c 1 .env)" ]] || echo >> .env
  printf '%s=%s\n' "$key" "$value" >> .env
  echo "Generated ${key}."
}

if ensure_secret JWT_SECRET "change-me-jwt-secret-please-use-setup-script" "$(openssl rand -hex 32)" \
  && [[ "$created" -eq 0 ]]; then
  echo "  Everyone has to sign in again."
fi
if ensure_secret ENCRYPTION_KEY "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff" "$(openssl rand -hex 32)" \
  && [[ "$created" -eq 0 ]]; then
  echo "  Saved GitHub and OpenAI tokens cannot be read any more. Enter them again in Settings"
  echo "  and reconnect private repositories."
fi
ensure_secret AGENT_TOKEN "change-me-agent-token" "$(openssl rand -hex 32)" || true
# An existing SonarQube volume keeps its old password, so replace the example
# value only when .env is new.
if [[ "$created" -eq 1 ]]; then
  ensure_secret SONARQUBE_ADMIN_PASSWORD "ChangeMe_sonar1!" "Bcs-$(openssl rand -hex 12)!9A" || true
else
  ensure_secret SONARQUBE_ADMIN_PASSWORD "" "Bcs-$(openssl rand -hex 12)!9A" || true
fi

mkdir -p data/scans data/cache data/sources data/agent
# Trivy writes its database here as root without capabilities, so the folder
# has to be writable for everyone. The others are only used by the API and worker.
chmod 777 data/cache || true

echo "Pulling images and building application services..."
docker compose pull
docker compose build
echo "Pulling scanner images (used by the worker)..."
docker pull semgrep/semgrep:1.97.0 || true
docker pull aquasec/trivy:0.58.1 || true
docker pull zricethezav/gitleaks:v8.21.2 || true
docker pull sonarsource/sonar-scanner-cli:11 || true
docker pull sonarqube:26.11.0.134175-community || true

echo
echo "Setup complete. Next:"
echo "  ./scripts/start.sh"
echo "  or: docker compose up -d"
