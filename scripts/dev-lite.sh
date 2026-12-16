#!/usr/bin/env bash
# Pared-down developer TUI: only what matters for QA, config, build/run.
set -euo pipefail
export PATH="$HOME/.bun/bin:$PATH"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
CYAN='\033[0;36m'; PINK='\033[38;5;205m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'
BOLD='\033[1m'; DIM='\033[2m'; NC='\033[0m'

header() {
  clear 2>/dev/null || true
  printf "%b" "${CYAN}${BOLD}"
  cat <<'EOF'
   ██╗██████╗
   ██║╚════██╗
   ██║ █████╔╝
  ██║ ╚═══██╗
  ╚███████╔╝
   ╚══════╝
EOF
  printf "%b\n" "${NC}${PINK}${BOLD}  🥋 J3 · DEV LITE${NC}"
  printf "%b\n" "${DIM}     fast local loop · no full QA gauntlet${NC}"
  printf "%b\n\n" "${DIM}     $(git branch --show-current 2>/dev/null || echo detached) · demo mode${NC}"
}

while true; do
  header
  printf "  %b▸ Quick actions%b\n" "$PINK$BOLD" "$NC"
  printf "  %b%s%b\n\n" "$DIM" "────────────────────────────────────────────" "$NC"
  cat <<'EOF'
  1  ▶  Run local (dev)
  2  🧹 Fresh DB (purge)
  3  🌱 Reseed fresh
  4  🏗  Rebuild full
  5  💾 Keep existing DB
  6  🧪 QA gauntlet (checks + e2e + smoke + component)
  7  🔥 Extended stress simulation
  8  🌐 Build web flavours
  9  📱 Build QA mobile (APK)
  10 📦 Release all platforms
  q  👋 Exit
EOF
  echo ""
  printf "  %bChoose › %b" "$YELLOW" "$NC"
  read -r c
  case "$c" in
    1) go run ./cmd/j3d -addr 127.0.0.1:8787 -db ./data/j3-demo.db -seed ;;
    2) bash scripts/db.sh fresh ;;
    3) bash scripts/db.sh reseed ;;
    4) bash scripts/db.sh rebuild ;;
    5) bash scripts/db.sh existing ;;
    6) bun run check && bun run test && bun run smoke && bash scripts/component-qa.sh ;;
    7) bash scripts/stress.sh ;;
    8) bun run build:flavors ;;
    9) bun run build:android:qa ;;
    10) bun run release ;;
    q|Q) printf "  %b👋 Bye!%b\n" "$GREEN" "$NC"; exit 0 ;;
  esac
  printf "\n  %bPress Enter to continue…%b" "$DIM" "$NC"; read -r _
done
