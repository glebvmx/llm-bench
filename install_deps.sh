#!/usr/bin/env bash
# install_deps.sh — check / install dependencies for the LLM Bench sandbox
#
# Usage:
#   ./install_deps.sh              # check + install missing (asks before sudo)
#   ./install_deps.sh --check      # check only, non-zero if required missing
#   ./install_deps.sh --yes        # install without confirmation
#
# shellcheck shell=bash

set -euo pipefail

CHECK_ONLY=0
ASSUME_YES=0

usage() {
  cat <<'EOF'
Usage: ./install_deps.sh [options]

Options:
  --check       Only report status; exit 1 if required deps missing
  --yes, -y     Install without interactive confirmation
  -h, --help    Show this help

Required (sandbox toolchain — all must be present):
  bash, python3 (>=3.11), curl
  go, terraform, kubectl, kubeconform, ansible-playbook, ansible-lint
  (Ollama server reachable via OLLAMA_HOST /api/version)

Also useful locally:
  ollama CLI (benchmark uses HTTP API)
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --check) CHECK_ONLY=1 ;;
    --yes|-y) ASSUME_YES=1 ;;
    -h|--help) usage; exit 0 ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
  shift
done

have_cmd() {
  command -v "$1" >/dev/null 2>&1
}

status_line() {
  local name="$1" kind="$2"
  if have_cmd "$name"; then
    printf '  [OK]      %-18s %s\n' "$name" "$(command -v "$name")"
  else
    printf '  [MISSING] %-18s (%s)\n' "$name" "$kind"
  fi
}

need_sudo() {
  [[ "$(id -u)" -ne 0 ]]
}

run_root() {
  if need_sudo; then
    if ! have_cmd sudo; then
      echo "Error: need root (or sudo) to install packages" >&2
      return 1
    fi
    sudo "$@"
  else
    "$@"
  fi
}

confirm() {
  local prompt="$1"
  if [[ "$ASSUME_YES" -eq 1 ]]; then
    return 0
  fi
  if [[ ! -t 0 ]]; then
    echo "Non-interactive shell; pass --yes to install." >&2
    return 1
  fi
  local ans
  read -r -p "$prompt [y/N] " ans
  [[ "$ans" =~ ^[Yy]$ ]]
}

detect_pkg_manager() {
  if have_cmd apt-get; then
    echo apt
  elif have_cmd dnf; then
    echo dnf
  elif have_cmd yum; then
    echo yum
  else
    echo none
  fi
}

install_ollama() {
  if ! have_cmd curl; then
    echo "Error: curl required to install ollama" >&2
    return 1
  fi
  curl -fsSL https://ollama.com/install.sh | run_root sh
}

install_go() {
  local pm
  pm="$(detect_pkg_manager)"
  case "$pm" in
    apt) run_root apt-get update -y && run_root apt-get install -y golang-go ;;
    dnf) run_root dnf install -y golang ;;
    yum) run_root yum install -y golang ;;
    *)
      echo "Error: cannot install go automatically" >&2
      return 1
      ;;
  esac
}

install_ansible() {
  local pm
  pm="$(detect_pkg_manager)"
  case "$pm" in
    apt) run_root apt-get update -y && run_root apt-get install -y ansible ;;
    dnf) run_root dnf install -y ansible ;;
    yum) run_root yum install -y ansible ;;
    *)
      echo "Error: cannot install ansible automatically" >&2
      return 1
      ;;
  esac
}

install_ansible_lint() {
  if have_cmd python3 && python3 -m pip --version >/dev/null 2>&1; then
    python3 -m pip install --user 'ansible-lint>=24,<26'
    export PATH="${HOME}/.local/bin:${PATH}"
    return 0
  fi
  local pm
  pm="$(detect_pkg_manager)"
  case "$pm" in
    apt)
      run_root apt-get update -y
      run_root apt-get install -y ansible-lint
      ;;
    dnf) run_root dnf install -y ansible-lint ;;
    yum) run_root yum install -y ansible-lint ;;
    *)
      echo "Error: cannot install ansible-lint (need pip or apt/dnf/yum package)" >&2
      return 1
      ;;
  esac
}

install_kubectl() {
  local arch ver url tmp
  arch="$(uname -m)"
  case "$arch" in
    x86_64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *)
      echo "Error: unsupported arch for kubectl: $arch" >&2
      return 1
      ;;
  esac
  ver="$(curl -fsSL https://dl.k8s.io/release/stable.txt)"
  url="https://dl.k8s.io/release/${ver}/bin/linux/${arch}/kubectl"
  tmp="$(mktemp)"
  curl -fsSL -o "$tmp" "$url"
  chmod +x "$tmp"
  run_root mv "$tmp" /usr/local/bin/kubectl
}

install_kubeconform() {
  local arch ver url tmp
  arch="$(uname -m)"
  case "$arch" in
    x86_64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *)
      echo "Error: unsupported arch for kubeconform: $arch" >&2
      return 1
      ;;
  esac
  if ! have_cmd tar; then
    echo "Error: tar required to install kubeconform" >&2
    return 1
  fi
  # Pin; override with KUBECONFORM_VERSION if needed.
  ver="${KUBECONFORM_VERSION:-0.6.7}"
  url="https://github.com/yannh/kubeconform/releases/download/v${ver}/kubeconform-linux-${arch}.tar.gz"
  tmp="$(mktemp -d)"
  curl -fsSL -o "$tmp/kubeconform.tar.gz" "$url"
  tar -xzf "$tmp/kubeconform.tar.gz" -C "$tmp"
  chmod +x "$tmp/kubeconform"
  run_root mv "$tmp/kubeconform" /usr/local/bin/kubeconform
  rm -rf "$tmp"
}

install_terraform() {
  local arch ver url tmp zipdir
  arch="$(uname -m)"
  case "$arch" in
    x86_64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *)
      echo "Error: unsupported arch for terraform: $arch" >&2
      return 1
      ;;
  esac
  if ! have_cmd unzip; then
    local pm
    pm="$(detect_pkg_manager)"
    case "$pm" in
      apt) run_root apt-get update -y && run_root apt-get install -y unzip ;;
      dnf) run_root dnf install -y unzip ;;
      yum) run_root yum install -y unzip ;;
      *)
        echo "Error: unzip required to install terraform" >&2
        return 1
        ;;
    esac
  fi
  # Pin to a recent stable; override with TERRAFORM_VERSION if needed.
  ver="${TERRAFORM_VERSION:-1.11.3}"
  url="https://releases.hashicorp.com/terraform/${ver}/terraform_${ver}_linux_${arch}.zip"
  tmp="$(mktemp -d)"
  zipdir="$tmp"
  curl -fsSL -o "$tmp/terraform.zip" "$url"
  unzip -qo "$tmp/terraform.zip" -d "$zipdir"
  chmod +x "$zipdir/terraform"
  run_root mv "$zipdir/terraform" /usr/local/bin/terraform
  rm -rf "$tmp"
}

echo "======== LLM Bench dependencies ========"
echo
echo "Required (base):"
status_line bash required
status_line python3 required
status_line curl required
if have_cmd python3; then
  ver="$(python3 -c 'import sys; print("%d.%d"%sys.version_info[:2])' 2>/dev/null || echo '?')"
  printf '  [info]    %-18s %s\n' "python3-version" "$ver"
fi
if have_cmd curl; then
  host="${OLLAMA_HOST:-127.0.0.1:11434}"
  [[ "$host" == http://* || "$host" == https://* ]] || host="http://${host}"
  if curl -sf "${host}/api/version" >/dev/null 2>&1; then
    printf '  [OK]      %-18s %s\n' "ollama-api" "$host"
  else
    printf '  [MISSING] %-18s (%s)\n' "ollama-api" "required"
  fi
fi
echo
echo "Required (validator toolchain):"
status_line go required
status_line terraform required
status_line kubectl required
status_line kubeconform required
status_line ansible-playbook required
status_line ansible-lint required
echo
echo "Also useful:"
status_line ollama local
echo

missing_required=()
have_cmd python3 || missing_required+=(python3)
have_cmd curl || missing_required+=(curl)
if have_cmd curl; then
  _h="${OLLAMA_HOST:-127.0.0.1:11434}"
  [[ "$_h" == http://* || "$_h" == https://* ]] || _h="http://${_h}"
  curl -sf "${_h}/api/version" >/dev/null 2>&1 || missing_required+=(ollama)
fi
unset _h

have_cmd go || missing_required+=(go)
have_cmd terraform || missing_required+=(terraform)
have_cmd kubectl || missing_required+=(kubectl)
have_cmd kubeconform || missing_required+=(kubeconform)
have_cmd ansible-playbook || missing_required+=(ansible-playbook)
have_cmd ansible-lint || missing_required+=(ansible-lint)

if [[ "$CHECK_ONLY" -eq 1 ]]; then
  if [[ ${#missing_required[@]} -gt 0 ]]; then
    echo "Required tool not found:"
    for t in "${missing_required[@]}"; do
      # Map ansible-playbook → ansible for consistent messaging with Python toolchain
      if [[ "$t" == "ansible-playbook" ]]; then
        echo "- ansible"
      else
        echo "- $t"
      fi
    done
    exit 1
  fi
  echo "All required sandbox dependencies are present."
  exit 0
fi

to_install=("${missing_required[@]}")

if [[ ${#to_install[@]} -eq 0 ]]; then
  echo "Nothing to install."
  exit 0
fi

echo "Will install: ${to_install[*]}"
if ! confirm "Proceed with install?"; then
  echo "Aborted."
  exit 1
fi

for pkg in "${to_install[@]}"; do
  echo
  echo ">>> installing $pkg ..."
  case "$pkg" in
    ollama) install_ollama ;;
    go) install_go ;;
    ansible-playbook) install_ansible ;;
    ansible-lint) install_ansible_lint ;;
    kubectl) install_kubectl ;;
    kubeconform) install_kubeconform ;;
    terraform) install_terraform ;;
    python3|curl)
      echo "Error: $pkg is a base system tool; install via your OS packages manually" >&2
      exit 1
      ;;
    *)
      echo "Error: no installer for $pkg" >&2
      exit 1
      ;;
  esac
done

# ansible-lint may land in ~/.local/bin
export PATH="${HOME}/.local/bin:${PATH}"

echo
echo "======== Recheck ========"
fail=0
for pkg in "${to_install[@]}"; do
  if have_cmd "$pkg"; then
    printf '  [OK]      %s\n' "$pkg"
  else
    printf '  [FAIL]    %s still missing\n' "$pkg"
    fail=1
  fi
done

if [[ "$fail" -eq 0 ]]; then
  echo
  echo "Done. Next: ./llm-bench test <model>"
  exit 0
fi
exit 1
