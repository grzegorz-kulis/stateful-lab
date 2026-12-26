# stateful-lab

**What does it take to keep the data behind an AI system fresh, correct,
observable and secure, also when parts of it fail?**

This repository answers that by building one complete AI data platform on
three small machines, breaking it on purpose, and publishing the numbers. It
is a public portfolio: the code, the decisions behind it and the failures are
all here.

## The system

One pipeline, extended phase by phase, rather than a collection of demos:

```mermaid
flowchart LR
    pg[(Postgres<br/>source documents)] -->|Debezium CDC| kafka[[Kafka]]
    kafka --> embed[Chunk and embed] --> vec[(pgvector)]
    kafka --> ice[(Iceberg on<br/>object storage)]
    vec --> api[Retrieval API] --> gw[LLM gateway]
    gw --> llm[Claude API /<br/>small local model]
    agent[MCP agent] --> gw
```

The questions each part has to answer with measurements:

| Part | Questions |
|---|---|
| **RAG data pipeline** | How long until a changed row is searchable? Does a deleted row really disappear from every copy? Does hybrid search with reranking beat plain vector search? |
| **LLM gateway** | What fails in LLM calls, and how much of it can limits, fallback and caching contain? At what cost and latency? |
| **MCP agent** | What can an agent with access to the platform be tricked into doing, and what do the guardrails stop? Does it survive being killed mid-task? |

It is self-hosted to learn how each part fails. The write-ups focus on
patterns that carry over to managed services.

## Where it stands

As of December 2026, the foundation is running and the pipeline is not built
yet.

| | |
|---|---|
| **Running** | Three k3s servers with embedded etcd; ArgoCD, Sealed Secrets, Prometheus and Grafana, all synced from this repo; ArgoCD and Grafana reachable only over Tailscale |
| **Built, waiting for Kafka** | [`kafka-probe`](services/kafka-probe/), a canary that detects lost, duplicated and late records |
| **Next** | First failure drills and their write-up, then Kafka, then Postgres CDC → pgvector |

Measured so far:

- **etcd on the wrong disk:** one node's first install picked a 5400 rpm HDD.
  etcd waited on I/O about 88% of the time and its API server timed out. On
  the NVMe SSD, I/O pressure is 0.6%. The unattended install now never picks a
  spinning disk.
- **etcd WAL fsync p99:** 4.0, 7.9 and 6.4 ms on the three nodes, against a
  10 ms limit.
- **Full power cycle:** the API is back about 20 s after boot, and every app
  returns to Healthy.

The [plan](docs/00-plan.md) has the roadmap (about 13 months from December
2026), the design decisions with their reasons, and a dated
[status log](docs/00-plan.md#status).

## How it is run

- **Git is the source of truth.** ArgoCD applies what is on `main`. CI renders
  the same manifests and checks them with kubeconform and conftest policies.
- **Rebuilding is routine.** Unattended Ubuntu install, Ansible for the hosts
  and k3s, GitOps for the rest. Runbooks cover
  [a full rebuild](docs/runbooks/bootstrap.md) and
  [replacing a node](docs/runbooks/replace-node.md).
- **Versions are pinned.** Renovate proposes upgrades as PRs; nothing merges
  itself.
- **No plaintext secrets, nothing public.** Only SealedSecrets in Git, enforced
  by policy and gitleaks. Services are reachable only from the tailnet.
- **Drills are measured.** Canaries and metrics run through every failure
  exercise, so a write-up reports outage duration, lost records and latency.

## Find your way around

| Path | What |
|---|---|
| [`docs/`](docs/) | Plan, design decisions, runbooks; write-ups as they are published |
| [`hosts/autoinstall/`](hosts/autoinstall/), [`ansible/`](ansible/) | Blank machine → Ubuntu → k3s node |
| [`bootstrap/`](bootstrap/), [`clusters/homelab/`](clusters/homelab/) | ArgoCD install, then one `Application` per component |
| [`apps/`](apps/) | One Kustomize directory per component, Helm charts pinned inside |
| [`services/`](services/) | Our own code, released by git tag |
| [`policy/`](policy/) | Rules every change must pass, with their tests |
| [`tailnet/`](tailnet/) | Tailscale access policy, tested on PRs and applied on merge |

## Run the checks

No cluster needed. Tools come from [mise](https://mise.jdx.dev), pinned in
`mise.toml`:

```bash
mise install
mise exec -- make ci                 # lint, render + validate, policy, unit tests, secret scan
mise exec -- make test-integration   # kafka-probe against a real Kafka (needs Docker)
```
