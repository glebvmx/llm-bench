#!/usr/bin/env bash
# Compatibility entry point. Installation is local to the sandbox cache.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
args=()
for option in "$@"; do
    case "$option" in
        --check) args=(--check) ;;
        --yes|-y) ;; # Preparation is non-interactive.
        --help|-h)
            echo "Usage: ./install_deps.sh [--check] [--yes]"
            echo "Prepare the Docker sandbox or check its local dependencies offline."
            echo "See sandbox/README.md for host requirements."
            exit 0 ;;
        *) echo "Unknown option: $option" >&2; exit 2 ;;
    esac
done
exec bash "$root/sandbox/prepare.sh" "${args[@]}"
