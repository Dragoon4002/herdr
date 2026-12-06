#!/usr/bin/env bash
# One-command Herdr bench install:
#   curl -fsSL https://raw.githubusercontent.com/snehendu098/herdr/main/install.sh | bash
set -euo pipefail

REPO="${HERDR_REPO:-https://github.com/snehendu098/herdr.git}"
DIR="${HERDR_DIR:-herdr}"
PORT="${HERDR_GATEWAY_PORT:-8000}"
COMPOSE=(docker compose -f deploy/docker-compose.yml)

say() { printf '\033[1;35m▸\033[0m %s\n' "$*"; }
die() { printf '\033[1;31m✗\033[0m %s\n' "$*" >&2; exit 1; }

command -v git >/dev/null || die "git is required"
command -v docker >/dev/null || die "Docker is required: https://docs.docker.com/get-docker/"
docker compose version >/dev/null 2>&1 || die "Docker Compose v2 is required"

if [ -d "$DIR/.git" ]; then
  say "Updating $DIR"
  git -C "$DIR" pull --ff-only
else
  say "Cloning $REPO"
  git clone --depth 1 "$REPO" "$DIR"
fi
cd "$DIR"

if [ ! -f .env ]; then
  cp .env.example .env
  # The executor key signs fund creation, trades and the HCS decision log; read from the terminal even when piped.
  if [ -z "${HEDERA_TESTNET_OPERATOR_KEY:-}" ] && [ -r /dev/tty ]; then
    printf 'Hedera testnet ECDSA private key (portal.hedera.com, leave blank to add later): ' >/dev/tty
    read -rs HEDERA_TESTNET_OPERATOR_KEY </dev/tty
    echo >/dev/tty
  fi
  if [ -n "${HEDERA_TESTNET_OPERATOR_KEY:-}" ]; then
    sed -i.bak "s|^HEDERA_TESTNET_OPERATOR_KEY=.*|HEDERA_TESTNET_OPERATOR_KEY=${HEDERA_TESTNET_OPERATOR_KEY}|" .env && rm -f .env.bak
  fi
  sed -i.bak "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 24)|" .env && rm -f .env.bak
  chmod 600 .env
fi

PROFILES=()
SCALE=()
if command -v nvidia-smi >/dev/null 2>&1 && docker info 2>/dev/null | grep -qi nvidia; then
  say "NVIDIA GPU found: Kronos forecasts run on CUDA"
  PROFILES=(--profile gpu)
  SCALE=(--scale forecast=0)
fi

say "Building and starting the stack (first run takes a few minutes)"
"${COMPOSE[@]}" ${PROFILES[@]+"${PROFILES[@]}"} up -d --build ${SCALE[@]+"${SCALE[@]}"}

say "Waiting for the setup code"
CODE=""
for _ in $(seq 1 90); do
  CODE=$("${COMPOSE[@]}" logs orchestrator 2>/dev/null | grep -o 'first-run setup code: [^ ]*' | tail -1 | awk '{print $4}' || true)
  [ -n "$CODE" ] && break
  sleep 2
done

echo
say "Herdr bench is running"
echo "   Open:        http://localhost:${PORT}/setup"
[ -n "$CODE" ] && echo "   Setup code:  ${CODE}" || echo "   Setup code:  run '${COMPOSE[*]} logs orchestrator | grep \"setup code\"'"
echo "   Wizard:      passphrase → AI model → wallet → risk → watchlist → fund → done"
echo "   Stop:        cd ${DIR} && ${COMPOSE[*]} down"
