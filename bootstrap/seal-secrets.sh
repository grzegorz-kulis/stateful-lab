#!/usr/bin/env bash
# Creates the SealedSecrets the platform needs, encrypted with the cluster's
# sealed-secrets key, in clusters/homelab/secrets/. Commit the output; ArgoCD
# applies it. Plaintext never touches disk.
#
# Usage: bootstrap/seal-secrets.sh <kube-context>
#   Prompts for the Tailscale OAuth client (tag:k8s-operator, scopes:
#   Devices Core + Auth Keys write) and generates a Grafana admin password.
set -euo pipefail

if [[ $# -ne 1 ]]; then
  echo "usage: $0 <kube-context>" >&2
  exit 2
fi
context=$1
out="$(cd "$(dirname "$0")/.." && pwd)/clusters/homelab/secrets"

# seal <namespace> <name> <output-file> <key=value>...
seal() {
  local namespace=$1 name=$2 file=$3
  shift 3
  local args=()
  for kv in "$@"; do args+=(--from-literal="$kv"); done
  kubectl create secret generic "$name" --namespace "$namespace" \
    --dry-run=client -o yaml "${args[@]}" \
    | kubeseal --context "$context" --format yaml > "$out/$file"
  echo "wrote clusters/homelab/secrets/$file"
}

read -rp "Tailscale OAuth client ID: " ts_id
read -rsp "Tailscale OAuth client secret: " ts_secret
echo
seal tailscale operator-oauth tailscale-operator-oauth.yaml \
  "client_id=$ts_id" "client_secret=$ts_secret"

grafana_password=$(openssl rand -base64 24)
seal monitoring grafana-admin monitoring-grafana-admin.yaml \
  "admin-user=admin" "admin-password=$grafana_password"
echo "Grafana admin password (store it in your password manager now):"
echo "  $grafana_password"
