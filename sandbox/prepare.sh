#!/usr/bin/env bash
# Populate immutable, public Linux/amd64 tool inputs before validation. No
# model responses or credentials are needed to provision the sandbox.
set -euo pipefail
umask 022

if (( $# > 1 )) || [[ $# == 1 && ${1:-} != --check ]]; then
    echo 'Usage: bash sandbox/prepare.sh [--check]' >&2
    exit 2
fi
docker=(docker)
if [[ ${LLM_BENCH_DOCKER_SUDO:-0} == 1 ]]; then
    docker=(sudo -n docker)
fi
for tool in docker curl git sha256sum unzip tar; do
    command -v "$tool" >/dev/null || { echo "Required tool not found: $tool" >&2; exit 1; }
done
# golang:1.25.6-bookworm, linux/amd64
image='golang@sha256:3c6d396d2248ce87bf47a45a418d44f899b27c225dcc34acf57a219ee850c375'
root=${LLM_BENCH_SANDBOX_DIR:-"$HOME/.cache/llm-bench/sandbox"}
if [[ ${1:-} == --check ]]; then
    "${docker[@]}" image inspect "$image" >/dev/null
    (cd "$root/tools-v1" && sha256sum --quiet -c manifest.sha256)
    echo "Verified Docker image and offline tools in $root"
    exit 0
fi
if ! "${docker[@]}" image inspect "$image" >/dev/null 2>&1; then
    "${docker[@]}" pull --platform linux/amd64 "$image"
fi

mkdir -p "$root"
root=$(cd "$root" && pwd -P)
stage=$(mktemp -d "$root/.prepare.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
# Warm only the public Go standard library. Each validator copies this
# read-only seed into its own private tmpfs, never back into the host cache.
seed="$root/stdlib-1.25.6"
if [[ ! -d $seed ]]; then
    mkdir "$stage/stdlib"
    "${docker[@]}" run --rm --pull=never --platform=linux/amd64 --network=none \
        --read-only --user "$(id -u):$(id -g)" --cap-drop=ALL --security-opt=no-new-privileges \
        --tmpfs=/tmp:rw,exec,nosuid,nodev,size=512m,mode=1777 \
        --mount "type=bind,src=$stage/stdlib,dst=/seed" --env=HOME=/tmp \
        --env=GOCACHE=/seed --env=CGO_ENABLED=0 --env=GOMAXPROCS=2 --env=GOPROXY=off \
        "$image" go build fmt os sort slices reflect context regexp encoding/json time strings
    chmod -R a+rX "$stage/stdlib"
    mv -T "$stage/stdlib" "$seed"
fi
dest="$root/tools-v1"
if [[ -e $dest ]]; then
    (cd "$dest" && sha256sum --quiet -c manifest.sha256)
    echo "Verified offline tools in $dest"
    exit 0
fi
tools="$stage/tools"
mkdir -p "$tools"
cd "$stage"

fetch() {
    curl --proto '=https' --proto-redir '=https' --fail --silent --show-error \
        --location --retry 3 --max-time 300 --output package "$1"
    printf '%s  package\n' "$2" | sha256sum -c -
}

fetch https://releases.hashicorp.com/terraform/1.9.8/terraform_1.9.8_linux_amd64.zip \
    186e0145f5e5f2eb97cbd785bc78f21bae4ef15119349f6ad4fa535b83b10df8
unzip -q package terraform -d "$tools"
provider() {
    local out="$tools/providers/registry.terraform.io/hashicorp/$1/$2/linux_amd64"
    mkdir -p "$out"
    fetch "https://releases.hashicorp.com/terraform-provider-$1/$2/terraform-provider-${1}_${2}_linux_amd64.zip" "$3"
    unzip -q package "terraform-provider-$1*" -d "$out"
}
provider null 3.2.4 9d32ac3619cfc93eb3c4f423492a8e0f79db05fec58e449dee9b2d5873d5f69f
provider aws 5.100.0 1589a2266af699cbd5d80737a0fe02e54ec9cf2ca54e7e00ac51c7359056f274
provider aws 6.13.0 2093c80d1078de757867c65a54da33f9e0cc72deb164b9f149a4380566de5a42

fetch https://github.com/yannh/kubeconform/releases/download/v0.6.7/kubeconform-linux-amd64.tar.gz \
    95f14e87aa28c09d5941f11bd024c1d02fdc0303ccaa23f61cef67bc92619d73
tar -xzf package -C "$tools" kubeconform
# Fetch the exact schema tree; do not use a moving default branch at run time.
schemas=d1c4696e4196b30341bd6831f1eaead0585ce936
git init -q schemas
git -C schemas remote add origin https://github.com/yannh/kubernetes-json-schema.git
git -C schemas config remote.origin.promisor true
git -C schemas config remote.origin.partialclonefilter blob:none
git -C schemas fetch --quiet --filter=blob:none --depth=1 origin "$schemas"
git -C schemas sparse-checkout set --no-cone '/v1.31.0-standalone-strict/'
git -C schemas checkout --quiet --detach "$schemas"
mv schemas/v1.31.0-standalone-strict "$tools/schemas"
test -s "$tools/schemas/deployment-apps-v1.json"
cd "$tools"
chmod -R a+rX .
chmod 755 terraform kubeconform providers/registry.terraform.io/hashicorp/*/*/linux_amd64/terraform-provider-*
find . -type f ! -name manifest.sha256 -print0 | sort -z | xargs -0 sha256sum > manifest.sha256
mv -T "$tools" "$dest"
echo "Installed offline tools in $dest"
