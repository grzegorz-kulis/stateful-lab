# stateful-lab

A home lab that grows into **one end-to-end AI data platform on Kubernetes**:
Postgres CDC → Kafka → embeddings → pgvector + Iceberg → LLM gateway → MCP
agent, traced end to end, and broken on purpose. Every failure drill is
measured and written up, with a focus on keeping the data layer of AI
systems fresh, correct, observable and secure.

Three small Ubuntu machines, k3s with embedded etcd, everything
managed through Git, nothing exposed outside a Tailscale tailnet.

## What's here

| Path | What |
|---|---|
| [`docs/00-plan.md`](docs/00-plan.md) | Goals, design decisions, 15-month roadmap, status |
| [`docs/runbooks/`](docs/runbooks/) | Bootstrap/rebuild, replacing a node (etcd member swap) |
| `hosts/autoinstall/` | Unattended Ubuntu install from a USB stick: blank machine → reachable by Ansible |
| `ansible/` | Hostname, Tailscale, host preparation, k3s install/upgrade/reset, one node at a time |
| `tailnet/` | Tailscale access policy, tested on PRs and applied on merge |
| `bootstrap/` | One-shot ArgoCD install; sealing the platform secrets |
| `clusters/homelab/` | App of apps: one ArgoCD `Application` per component |
| `apps/` | One Kustomize directory per component, Helm charts pinned inside |
| `services/kafka-probe/` | Kafka canary: sequence-numbered round trips → loss, duplicates, latency as Prometheus metrics |
| `policy/` | Rules every change must pass: no plaintext Secrets, pinned images and charts, hardened own workloads |

## Principles

- **Pinned and deliberate.** Every tool, chart, image and the k3s version is
  pinned in exactly one place; Renovate proposes upgrades as PRs.
- **CI validates what ArgoCD applies.** Apps are rendered with the same
  `kustomize build --enable-helm` ArgoCD runs, then checked with kubeconform
  and conftest.
- **No secrets in Git.** Only SealedSecrets, enforced by policy and gitleaks.
- **Measured drills.** Canaries run during every failure exercise, so
  write-ups report numbers, not impressions.

## Working on it

```bash
mise install          # pinned toolchain (mise.toml)
make ci               # lint, render + validate, policy, unit tests, secret scan
make test-integration # kafka-probe against a real Kafka (needs Docker)
```

Building or rebuilding the cluster, from blank machines or from a running
one: [bootstrap runbook](docs/runbooks/bootstrap.md). In short, USB-boot each
machine once, then `make hosts kubeconfig bootstrap`.

## Status

Month 1: repository and automation ready, not yet applied to the nodes. See
the status log at the bottom of [the plan](docs/00-plan.md#status).
