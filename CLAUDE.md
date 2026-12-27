# stateful-lab

A 3-node k3s homelab built as one end-to-end AI data platform and a public portfolio. `docs/00-plan.md` holds the roadmap and the design decisions: read it before any design change, keep its decisions unless the change is agreed, and add a dated line to its Status section when a milestone completes (update the README's status and roadmap summary with it).

## Layout

- `hosts/autoinstall/`, `ansible/`: unattended Ubuntu install, host prep, k3s install/upgrade/reset
- `bin/lab`: power the nodes on and off (`lab up|down [host]`)
- `tailnet/`: the whole Tailscale access policy, tested on PRs and applied on merge to `main`
- `bootstrap/`: one-shot ArgoCD install and secret sealing
- `clusters/homelab/`: app of apps, one ArgoCD Application per app; `secrets/` holds SealedSecrets only
- `apps/<name>/`: one Kustomize directory per app
- `services/<name>/`: our own code (Go for infra tooling, Python for AI-side services), released by git tag
- `policy/`: conftest rules and their tests; `docs/`: plan, runbooks, write-ups
- `.claude/skills/`: project skills; `verify` checks a change and the running cluster, `run-drill` prepares and measures a failure drill, `write-up` drafts the public write-up from its notes
- `.render/`, `apps/*/charts/`: generated and git-ignored; search with `git grep` to skip them

## Rules

- Done means `mise exec -- make ci` passes (lint, validate, policy, tests, gitleaks). Run it before calling a change finished. It leaves out the Kafka integration tests: when `services/kafka-probe` changes, also run `mise exec -- make test-integration` (needs Docker). Once a change is on the cluster, check it with the `verify` skill.
- One rendering path: every app is Kustomize; Helm charts go through `helmCharts:` with a pinned `version:`. What `make render` produces is exactly what ArgoCD applies. An app is deployed only once it has an Application in `clusters/homelab/`; `apps/kafka-probe` has none until the Kafka phase.
- Label our own workloads `app.kubernetes.io/part-of: stateful-lab`. The policy checks for memory requests/limits and `runAsNonRoot` apply only to workloads with that label, so one without it passes unchecked.
- `make ci`, the release workflow and Renovate's image rule name `kafka-probe` explicitly. Wire a new service into the `Makefile`, `.github/workflows/` and `renovate.json`, or `make ci` passes without testing it.
- Each version is pinned in one place: `mise.toml` (CLIs), `ansible/inventory/group_vars/all.yaml` (k3s, Tailscale), `ansible/requirements.yaml` (collections), `version:` in `apps/*/kustomization.yaml` (charts), `apps/*/deployment.yaml` (our images), `go.mod`, `uv.lock`. Two versions are repeated and must move together: Go (`mise.toml`, `go.mod`, the service's `Dockerfile`) and the Kubernetes minor (`k3s_version`, `kubectl` in `mise.toml`, `K8S_VER` in the `Makefile`). Renovate proposes bumps; nothing auto-merges.
- Never commit a secret: the repo is public. Secrets are SealedSecrets created by `bootstrap/seal-secrets.sh`, which the user runs, because it prompts for credentials and prints a new Grafana password. gitleaks scans commits, not the working tree, so run `mise exec -- make secrets` again after committing and before pushing.
- GitHub Actions: pin every action to a full commit SHA with a version comment; keep `permissions` minimal.
- A component gets an `apps/` directory when its phase starts, not before. Keep each component's memory against the budget table in the plan.
- When a policy check fails, fix the change, not the policy, unless we agree the policy is wrong.

## Power

The machines are often powered off on purpose. If all three are unreachable (`kubectl` times out, Tailscale shows them offline), assume they are off, not broken: say so and offer `bin/lab up` instead of debugging. If only some are unreachable, look into it.

- `bin/lab up [nuc|g3|g10]` wakes all three nodes, or one, with Wake-on-LAN. The magic packet is a LAN broadcast, so it works only from the home LAN, not over Tailscale.
- `bin/lab down [nuc|g3|g10]` shuts them down over SSH. Without a host it asks for confirmation on the terminal, so the user runs it.

## Safety

These act on the real nodes, the live cluster or the public, so ask before running them:

- `make hosts|kubeconfig|bootstrap|reset|wake|shutdown`, `bin/lab`, `ansible-playbook`, and changes made on a node over SSH. `make reset` deletes the cluster and all its data.
- Any `kubectl` command that changes the cluster.
- Merging or pushing to `main`: ArgoCD deploys it within minutes, with prune and self-heal on, and a change under `tailnet/` replaces the live access policy.
- Pushing a `<service>/v*` tag: it publishes a public image.

Run these without asking: every target `make ci` runs, `verify.sh`, and `kubectl get/describe/logs`. Don't print the values of Secrets. The laptop has other clusters too, so pass `--context stateful-lab`.

etcd needs two of the three nodes. Reboot, drain or restart one node at a time, and only while the other two are healthy.

The cluster's desired state lives in Git; prefer a commit that ArgoCD syncs over a manual change, which self-heal would revert. To rebuild the cluster or replace a node, follow `docs/runbooks/`.

## Writing

Docs are public and in English. Write plainly, quote measured numbers, and never mention employer-internal names, systems or incidents.
