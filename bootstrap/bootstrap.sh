#!/usr/bin/env bash
# One-shot: install ArgoCD from apps/argocd, then hand the cluster to Git.
# After this, every change goes through clusters/homelab/ (ArgoCD manages
# itself too). Safe to re-run.
#
# Usage: bootstrap/bootstrap.sh <kube-context>
set -euo pipefail

if [[ $# -ne 1 ]]; then
  echo "usage: $0 <kube-context>" >&2
  exit 2
fi
context=$1
cd "$(dirname "$0")/.."

kc() { kubectl --context "$context" "$@"; }

kc cluster-info >/dev/null

echo "==> Installing ArgoCD into context '$context'"
kustomize build --enable-helm apps/argocd \
  | kc apply --server-side --force-conflicts -f -

kc -n argocd rollout status deployment/argocd-server --timeout=5m
kc -n argocd rollout status deployment/argocd-repo-server --timeout=5m

echo "==> Handing over to Git (clusters/homelab/root.yaml)"
kc apply -f clusters/homelab/root.yaml

cat <<MSG

ArgoCD is installed and syncing clusters/homelab.
Next: seal the platform secrets (docs/runbooks/bootstrap.md, step 6):
  bootstrap/seal-secrets.sh $context
Initial admin password:
  kubectl --context $context -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d
MSG
