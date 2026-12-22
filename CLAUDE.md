# stateful-lab

A 3-node k3s homelab built as one end-to-end AI data platform and a public portfolio. `docs/00-plan.md` holds the roadmap and the design decisions: read it before any design change, keep its decisions unless the change is agreed, and add a dated line to its Status section when a milestone completes.

## Layout

- `hosts/autoinstall/`, `ansible/`: unattended Ubuntu install, host prep, k3s install/upgrade/reset
- `bin/lab`: power the nodes on and off (`lab up|down [host]`)
- `bootstrap/`: one-shot ArgoCD install and secret sealing
- `clusters/homelab/`: app of apps, one ArgoCD Application per app; `secrets/` holds SealedSecrets only
- `apps/<name>/`: one Kustomize directory per app
- `services/<name>/`: our own code (Go for infra tooling, Python for AI-side services), released by git tag
- `policy/`: conftest rules and their tests; `docs/`: plan, runbooks, write-ups

## Rules

- Done means `mise exec -- make ci` passes (lint, validate, policy, tests, gitleaks). Run it before calling a change finished.
- One rendering path: every app is Kustomize; Helm charts go through `helmCharts:` with a pinned `version:`. What `make render` produces is exactly what ArgoCD applies.
- Each version is pinned in exactly one place: `mise.toml` (CLIs), `ansible/inventory/group_vars/all.yaml` (k3s, Tailscale), `version:` in `apps/*/kustomization.yaml` (charts), `go.mod`, `uv.lock`. Renovate proposes bumps; nothing auto-merges.
- Never commit a secret. Secrets are SealedSecrets created by `bootstrap/seal-secrets.sh`; the policy tests and gitleaks enforce it.
- GitHub Actions: pin every action to a full commit SHA with a version comment; keep `permissions` minimal.
- A component gets an `apps/` directory when its phase starts, not before. Keep each component's memory against the budget table in the plan.
- When a policy check fails, fix the change, not the policy, unless we agree the policy is wrong.

## Safety

`make hosts`, `make kubeconfig`, `make bootstrap`, `make reset`, `ansible-playbook` and any `kubectl` command that changes the cluster act on the real nodes. Ask before running them. Read-only `kubectl get/describe/logs` is fine. The cluster's desired state lives in Git; prefer a commit that ArgoCD syncs over a manual change.

## Writing

Docs are public and in English. Write plainly, quote measured numbers, and never mention employer-internal names, systems or incidents.
