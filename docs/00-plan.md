# Homelab plan

Reference for future work (including separate Claude sessions). Written
2026-11-07, revised 2026-11-11, rewritten 2026-11-12 when this repository
(`stateful-lab`) replaced `nuc-test`, refocused 2026-12-03 on one end-to-end
AI data platform, extended 2026-12-04 with data governance, retrieval quality,
index migrations and agent safety; reordered and trimmed 2026-12-25.

## Context

- Owner: Senior SRE (Cassandra, Kafka, Zookeeper, AWS RDS/Aurora in production at a payments company).
- Career goal (revised 2026-12-03): AI/data platform engineer with deep reliability skills, i.e. the person who keeps the data layer of AI systems fresh, correct, observable and secure. Targeting EU remote roles such as AI Platform, ML/AI Infrastructure, Data Platform (AI) or SRE for LLM platforms. Career plan: `~/Documents/career/career-plan.md`.
- Purpose of the homelab: build **one end-to-end AI data platform** that covers what the day job does not (CDC, RAG pipelines, lakehouse, LLM gateway, agents/MCP), and serves as a **public portfolio**, since all work-related code is private. Avoid lock-in to self-hosted Cassandra/Kafka: write-ups focus on patterns that transfer to managed services.
- Time budget: ~2 hours/day. Weekly rhythm: 3 days build, 1 day break things on purpose, 1 day write up.

## Hardware and network

| Host | Role today | LAN IP | Notes |
|---|---|---|---|
| `nuc` | k3s server (etcd, `cluster-init`) | 192.168.1.100 | |
| `gmktec-g3` | k3s server (etcd) | 192.168.1.101 | NIC `enp3s0` |
| `gmktec-g10` | k3s server (etcd) | 192.168.1.102 | |

- Ubuntu, same LAN (`192.168.1.0/24`, switch), 16 GB RAM / 256 GB disk each, no GPU.
- Remote access through Tailscale (SSH and kubectl by MagicDNS name).
- **Three servers from day one**: a 3-member embedded etcd that survives one node down. Every server also runs workloads. Two servers is never a resting state (quorum of 2 is 2: either one down stops the API).

## Key design decisions (keep these unless there is a reason to revisit)

1. **Cluster traffic over the LAN, Tailscale only for operator access** (kubectl, Grafana, ArgoCD). Avoids WireGuard overhead and the 1280 MTU on latency-sensitive gossip/replication/etcd traffic, and avoids overlay-on-overlay MTU issues. Nodes join via LAN IPs; flannel is pinned to the LAN interface (`lan_iface`). Nothing exposed publicly; Tailscale ACLs restrict access to own devices. No subnet router: pod and service CIDRs are not advertised to the tailnet.
2. **k3s with embedded etcd on all three nodes** (tolerates 1 node down). Cost: ~0.5 GB more per node than an agent; the real risk is etcd fsync latency on disks shared with Kafka and Cassandra, watched in Grafana (`etcd_disk_wal_fsync_duration_seconds` p99 < 10 ms).
3. **Local persistent volumes (k3s local-path), no Longhorn/Ceph.** Postgres, Kafka and Cassandra replicate themselves; storage-level replication wastes disk and adds failure modes.
4. **GitOps with ArgoCD**, app-of-apps, ArgoCD manages itself. Public repo, **never commit secrets**: Sealed Secrets (enforced by a policy test). The sealing key is backed up offline. Vault is deliberately gone: manual unseal of a 3-replica HA cluster was a large ops tax for a lab.
5. **Tailscale Kubernetes operator** exposes ArgoCD and Grafana on the tailnet only. Traefik and ServiceLB disabled.
6. **Operators for stateful systems:** CloudNativePG for Postgres, Strimzi for Kafka (including Kafka Connect for Debezium), K8ssandra for Cassandra (comparison phase only).
7. **CPU embeddings** with a small model (~384 dimensions, e.g. all-MiniLM class) in a Python service (sentence-transformers). Enough at lab scale.
8. **Pin everything, upgrade deliberately.** One place per pin: `mise.toml` (CLIs, including Python and `uv`), `ansible/inventory/group_vars/all.yaml` (k3s, Tailscale), `version:` in each `apps/*/kustomization.yaml` (charts), `go.mod`, and `uv.lock` per Python service. Renovate opens PRs; nothing auto-merges into the platform.
9. **One rendering path.** Every app is a Kustomize directory; Helm charts are inflated through `helmCharts:` (ArgoCD runs with `--enable-helm`). CI renders exactly what ArgoCD applies and validates it (kubeconform + conftest policies).
10. **Measure, don't assume.** Drills run with a canary (`kafka-probe` for Kafka, more to come) so write-ups quote numbers: outage duration, lost records, latency.
11. **One system, not separate topics.** Every phase extends the same pipeline: Postgres CDC → Kafka → embeddings → pgvector (+ Cassandra comparison) + Iceberg → LLM gateway → MCP agent, traced end to end with OpenTelemetry. A component gets an `apps/` directory when its phase starts, not before.
12. **No GPU purchase.** Generation goes through the Claude API via the gateway; a small local model (Ollama, CPU) only for fallback tests; rent a GPU by the hour for any vLLM/serving experiments.
13. **Object storage:** single-node S3-compatible store for Iceberg (MinIO, Garage or SeaweedFS; check each project's maintenance and licensing status before choosing). Optionally swap to real S3 later to show the design works on managed services.
14. **Python for the AI side, Go for infrastructure tooling** (decided 2026-12-04; target job ads ask for Python far more than Go or Rust). Python: embedder, reranker, retrieval API, evals, MCP server and agent, and any Airflow work. Go: `kafka-probe` and other canaries and infra tools. Python services get the same bar as Go ones: `uv` lockfile, ruff, type checks, pytest in `make ci`, pinned base images, released by tag. Add `python` and `uv` to `mise.toml` with the first Python code, not before. The reliability angle to show: model memory per worker, concurrency limits, cold starts, async vs worker processes, behaviour under failure.

## Memory budget per machine (planned, 3 nodes)

| Component | Memory |
|---|---|
| k3s (server, embedded etcd) + system | ~1.5 GB |
| ArgoCD, sealed-secrets, Tailscale operator | ~1 GB |
| Kafka (Strimzi KRaft, combined controller+broker, 1 GB heap) + Kafka Connect | ~3 GB |
| Postgres (CloudNativePG, one instance per node, pgvector) | ~1.5 GB |
| Prometheus + Grafana + tracing backend (e.g. Tempo) | ~2–2.5 GB |
| Object store, pipeline services, embeddings, gateway | ~3 GB |
| Headroom | ~2 GB |

Cassandra (K8ssandra, ~4 GB per node) runs only during the short comparison
in Month 8 and is scaled down afterwards; it uses the headroom plus whatever the measured
baseline frees up. Re-check against the real baseline measured at the end of
Month 1. One Kafka broker and one Postgres instance per node. The CPU
reranker and embedding models fit in the pipeline-services line (~1 GB).

## Repository layout

```
stateful-lab/
  hosts/autoinstall/      # unattended Ubuntu install (USB stick), same for every node
  ansible/                # hostname, Tailscale, host prep, k3s install/join/upgrade/reset
  tailnet/                # Tailscale policy, applied from Git
  bootstrap/              # one-shot ArgoCD install, secret sealing
  clusters/homelab/       # app of apps: one Application per app, sync waves
    secrets/              # SealedSecrets only
  apps/<name>/            # Kustomize (+ pinned helmCharts) per app
  services/<name>/        # our own code (Go for infra tooling, Python for the AI side), released by git tag
  policy/                 # conftest rules + their unit tests
  docs/                   # this plan, runbooks, write-ups (portfolio)
```

`make ci` runs every check locally exactly as CI does (`mise install` first).

## Roadmap (revised 2026-12-25)

At ~2 h/day, plan for about 13 months, with Month 1 = December 2026. **Order: Postgres CDC → Kafka → pgvector first**, published in pieces, because Postgres and CDC are useful on any data platform; the LLM gateway and MCP agent come after it. Publish a short write-up every 6–8 weeks rather than waiting for a must-ship to be complete. Most time goes to three parts of the system, each with a **must-ship** write-up; everything else is a bonus:

1. **RAG data pipeline**: freshness, deletes reaching every copy of the data, failure behaviour, retrieval evals (vector vs hybrid + reranking)
2. **LLM gateway**: SLOs, caching, cost and latency
3. **MCP agent**: guardrails, identity, audit, prompt-injection containment, crash-safe agent state

| Window | Focus | Outcome |
|---|---|---|
| Months 1–2 (Dec–Jan) | k3s (3 servers), ArgoCD, Sealed Secrets, monitoring. **Strimzi 0.45 spike** (see below) | Reproducible cluster, etcd quorum drill and node replacement documented. **First short write-up, by end of March 2027 at the latest**: foundation drill, including etcd fsync latency on shared disks |
| Month 3 (Feb; 3–5 weeks, keep it lean) | Kafka via Strimzi: start with ZooKeeper on Kafka 3.9 (Strimzi **0.45.2**, the last release with ZooKeeper), **migrate ZooKeeper → KRaft** (required before Kafka 4.x; also mirrors the day job), then move to a KRaft-only release (see path below). `kafka-probe` runs throughout | Short migration write-up with rollback points and probe evidence (bonus, not must-ship) |
| Months 4–5 (Mar–Apr) | **RAG data pipeline, part 1: CDC → pgvector.** Postgres (CloudNativePG) holds the source documents → Debezium CDC via Kafka Connect → Python service chunks and embeds → **pgvector** as the main vector store → retrieval API (Python, e.g. FastAPI). OpenTelemetry tracing end to end. Define a **freshness SLO** (source change → searchable). **Deletes:** a row deleted in Postgres must disappear from chunks and vectors (GDPR-style right to erasure), with a check that proves it. Drills: kill the embedder, lag Kafka, fail over Postgres, fill the disk, delete during a backlog | Write-up: CDC to pgvector with freshness/latency numbers, deletion proof and failure behaviour per component |
| Months 6–7 (May–Jun) | **RAG data pipeline, part 2: retrieval quality and lakehouse.** Measure retrieval with a small labelled question set (recall@k). **Hybrid search + reranking:** Postgres full-text (BM25-like) combined with pgvector, then a small CPU cross-encoder reranker; compare against vector-only. Then an **Iceberg** sink on object storage, with deletes reaching it too. If time allows: redact personal data before embedding, and filter retrieval by per-document permissions (otherwise both move to the MCP phase) | **Must-ship 1, by end of June 2027**: part 1 plus eval results (vector vs hybrid vs reranked) and deletes reaching Iceberg. If time runs short, Iceberg slips, not the write-up |
| Month 8 (Jul) | **Second index, done like a production migration.** Switch to a different embedding model with zero downtime: build a new index alongside the old one, dual-write, backfill by replaying Kafka, compare evals, switch reads, keep a rollback path. **Cassandra 5 vector search (SAI)** via K8ssandra gets about a week as a comparison (operations, failure behaviour, latency), then is scaled down; first thing to cut | Write-up: blue/green re-embedding migration on pgvector, with the Cassandra 5 comparison as one section |
| Months 9–10 (Aug–Sep) | **LLM gateway** (e.g. LiteLLM) in front of the Claude API and a small local model: rate limits, fallback, provider prompt caching plus a semantic cache, cost and latency per request in Grafana, SLOs. A RAG answer endpoint goes through it. Optional: a few weekends of vLLM on a rented GPU | **Must-ship 2**: what fails in LLM calls and how the gateway contains it, with numbers |
| Months 11–12 (Oct–Nov) | **MCP agent ops.** MCP server(s) exposing platform state (Kafka consumer lag, Postgres replication, pipeline freshness, Prometheus queries); a triage agent used during drills. Real authentication and authorization: short-lived credentials, per-tool permissions, workload identity / mTLS, audit log; read-only by default, human approval for any action. **Prompt injection:** plant malicious instructions in a corpus document and in a tool output, and show what the guardrails contain (reference: OWASP Top 10 for LLM applications). **Agent state:** conversation history and checkpoints in Postgres; kill the agent mid-task and show it resumes or fails safely. Evaluate the agent on recorded drills | **Must-ship 3**: guardrails, identity model, injection test results, crash behaviour, agent eval results |
| Month 13 (Dec) | Polish write-ups; link the repo from CV and LinkedIn. Optional: swap one piece to a managed service (S3 instead of the local object store, or a managed Kafka free tier); one conference talk built from the write-ups (Current/Kafka Summit, KubeCon Data on Kubernetes Day); small upstream contributions (Strimzi, CloudNativePG, Debezium) | Finished portfolio; anything else is a bonus |
| Optional, any time | CKA (only if cheap; helps with HR filters) | Credential |

**Not doing for now:** Apache Flink, fine-tuning, A2A, GPU clusters, deeper Cassandra internals, feature stores, dedicated vector databases (Qdrant, Milvus, Weaviate: know what they are for, don't run them).

If a phase slips, cut its scope rather than the next must-ship.

### Side tasks, done through the lab (a few hours each, not phases)

- **Python warm-up before the pipeline phase** (Months 2–3): write `services/drill-report/` in Python. Given a drill's start and end time, it queries Prometheus (etcd, node and `kafka-probe` metrics) and prints the numbers table the write-ups need (outage duration, lost records, latency percentiles). Useful immediately for `docs/01-foundation.md` and the KRaft write-up, and sets up the Python toolchain (`uv`, ruff, type checks, pytest, CI, image build, release by tag) before the AI services depend on it. Once it works, write a `new-service` Claude skill (`.claude/skills/`) from it, to scaffold the later Python services the same way.
- **ML fundamentals by measuring** (during Months 4–10, ~15–20 h total): enough to talk with ML engineers. Learn embeddings, transformers, tokens, quantization and how inference uses memory (KV cache), and check each against the lab: compare two or three embedding models (dimensions, speed, recall@k), and run the local Ollama model at different quantization levels (tokens/s, memory, answer quality on CPU). Notes in `docs/notes/ml-fundamentals.md`.
- **EU AI Act, one page** (Months 11–12, next to the audit log): which logging, traceability and human-oversight obligations exist and on what timeline, mapped to what the lab already does (tracing, audit log, evals, human approval). `docs/notes/ai-act.md`.

### How the lab maps to the career plan

Each phase proves a skill that target roles (AI Platform, ML/AI Infrastructure, Data Platform for AI, SRE for LLM platforms) ask for, using patterns that transfer to managed services:

| Phase | Skill it proves | Transfers to |
|---|---|---|
| Foundation | Kubernetes, GitOps, pinned and policy-checked platform, measured drills | Any platform team |
| Kafka + KRaft | Streaming operations and migrations | MSK, Confluent, Redpanda, Aiven |
| RAG pipeline | CDC, RAG data engineering, freshness SLOs, deletes/GDPR, retrieval evals, hybrid search | Any RAG stack; Postgres everywhere |
| Second index | Zero-downtime re-embedding, vector store trade-offs | Any vector store, managed or not |
| LLM gateway | LLMOps: SLOs, caching, cost/latency, fallback | Any team calling model APIs |
| MCP agent | Agents, MCP, agent identity/authorization, prompt-injection defence, durable agent state | AI platform and security teams |
| Managed swap, talk (optional) | Design across self-hosted and managed; visibility | Data-infra vendors, AI-first companies |
| Side tasks | ML literacy, EU AI Act awareness | Interviews, EU fintech |
| All AI-side services | Production Python (packaging, typing, tests, running model services reliably) next to Go for infra | The language most AI/data job ads ask for |

Career plan and target roles: `~/Documents/career/career-plan.md`.

### Kafka phase: risks and path (decided 2026-11-12)

Strimzi is at 1.3.x today; 1.0 removed the `v1beta2` API and ZooKeeper support
ended with 0.45. The migration therefore spans much more than one operator:

1. **Spike in Month 2 (on k3d, ~1 evening):** does Strimzi 0.45.2 + Kafka 3.9
   with ZooKeeper run on the pinned k3s (v1.36)? If not, the fallback is a
   dedicated k3d cluster on an older Kubernetes for the ZooKeeper part only;
   decide before Month 3, not during it.
2. Strimzi 0.45.2, Kafka 3.9 on ZooKeeper (`v1beta2` CRs), `kafka-probe`
   producing from day one. While adding it, write the `add-component` Claude
   skill (`.claude/skills/`): the checklist for every new `apps/` directory.
3. ZooKeeper → KRaft migration on 0.45.2 (the write-up's core). Record each
   phase's probe metrics and the rollback point.
4. Strimzi 0.46 → 0.49 one release at a time; convert all CRs in Git to the
   `v1` API (Strimzi's conversion tool) before leaving 0.49.
5. Strimzi 1.x, Kafka 4.x. Consumer lag comes from Strimzi's built-in
   `kafkaExporter`, not Burrow.

Steps 4–5 must be done before the pipeline phase adds Kafka Connect, so
Debezium runs on a supported Strimzi. If Month 3 overruns, keep them and cut
the write-up, not the other way round.

Kafka topics in the lab follow production rules: `replicas: 3`,
`min.insync.replicas: 2`, brokers with **required** pod anti-affinity (one per
node), so a single node loss never blocks producers.

## Month 1 in detail

### Week 1: hosts and k3s

Everything below is codified in `ansible/`; the plan only records the why.

Rebuilding is routine, not an event: the only hand work per machine is booting
two USB sticks ([runbook](runbooks/bootstrap.md)).

- DHCP reservations in the router (once).
- Ubuntu Server LTS from `hosts/autoinstall/` (unattended: user, GitHub SSH keys, no swap).
- `make hosts` (`ansible-playbook site.yaml`):
  - hostname from the inventory; Tailscale pinned (`tailscale_version`), joined with a `tag:lab-node` auth key
  - swap off (Cassandra best practice; swap hides the memory pressure drills should surface)
  - sysctls: `vm.max_map_count=1048575`, `vm.swappiness=1`, `fs.file-max=1048576`
  - clock must be NTP-synchronised (Cassandra orders writes by timestamp); the play fails otherwise
  - ufw: allow LAN, pod network `10.42.0.0/16`, service network `10.43.0.0/16`, `tailscale0`; deny other inbound
  - Wake-on-LAN kept on at boot (netplan `wakeonlan: true`, inventory `mac` checked against the NIC); `bin/lab up|down [host]` powers the lab on and off
  - unattended upgrades never reboot automatically (two nodes rebooting together loses etcd quorum); reboot by hand, one node at a time
  - k3s pinned (`k3s_version`), installed from the release-tagged install script; first server `cluster-init`; others join over the LAN IP; `tls-san` = the server's Tailscale name + IP; traefik and servicelb disabled; `etcd-expose-metrics: true`
  - upgrades: bump `k3s_version`, re-run; servers roll `serial: 1`
- `make kubeconfig` → `~/.kube/stateful-lab.yaml`. Port 6443 is reachable only by own devices: `tailnet/policy.hujson`, applied from Git by the `tailnet` workflow.
- `make reset CONFIRM=stateful-lab` wipes k3s on every node; `make hosts` rebuilds it.

### Weeks 2–3: GitOps

[Bootstrap runbook](runbooks/bootstrap.md): `bootstrap/bootstrap.sh` installs
ArgoCD once from `apps/argocd` and applies `clusters/homelab/root.yaml`; from
then on everything (ArgoCD included) changes only through Git. Seal the
Tailscale OAuth client and Grafana admin with `bootstrap/seal-secrets.sh`;
back up the sealing key.

### Weeks 3–4: monitoring + first drill

`kube-prometheus-stack` (7d / 18 GB retention on a 20Gi local-path volume,
Alertmanager off, Grafana admin from a SealedSecret, k3s-specific scrape
targets fixed: etcd on :2381, no scheduler/controller-manager/proxy targets).

Before the drill, write two Claude Code skills in `.claude/skills/`:
`run-drill` (Claude prepares the drill plan and does the measuring; the
breaking is done by hand) and `write-up` (Claude drafts the write-up from the
drill's notes and numbers).

First drill (write-up `docs/01-foundation.md`), watching Grafana and
`kafka-probe` once Kafka exists:
1. Power off one server: the API keeps working; leader re-election visible in
   etcd metrics. Measure the API blip. Pods on that node: eviction after the
   default 5 min `tolerationSeconds`; local-path PVs pin pods to the dead node,
   observe what that means.
2. Power it back on, wait for 3 healthy etcd members.
3. Power off two servers: the API stops (no quorum), running pods keep
   running. Power one back: measure time to recovery.
4. [Replace a node](runbooks/replace-node.md): reinstall one machine from USB
   and rejoin it. Time it end to end.

### Month 1 done when

- [ ] k3s cluster from `ansible-playbook site.yaml`, reachable only over the tailnet
- [ ] Everything except the ArgoCD bootstrap deployed from Git; `make ci` green
- [ ] Sealing key backed up offline, restore tested once
- [ ] Grafana showing node, cluster and etcd metrics
- [ ] One documented failure drill
- [ ] Memory baseline per node recorded (input for sizing Kafka, Postgres and later Cassandra)
- [ ] `actionlint` and `zizmor` (GitHub Actions security) added to `make lint`
- [ ] `run-drill` and `write-up` Claude skills written (before the drill)

## Lessons from nuc-test (kept for the write-ups)

`nuc-test` (last commit 2026-03-18) is archived as-is. What it taught:

- Unpinned versions (`ArgoCD stable`, unpinned k3s, `alpine:latest`, `targetRevision: HEAD`) make a rebuild a different cluster. → Everything pinned, Renovate PRs.
- Plaintext secrets in a public repo (`changeit`, `prom-operator`). → Policy test rejects `kind: Secret`; gitleaks in CI.
- A `.gitignore` that listed tracked Kafka manifests. → Generated files only in `.gitignore`.
- 3 Kafka brokers on 2 nodes with *preferred* anti-affinity plus `min.insync.replicas: 2` and 2-replica topics: one node loss blocked writes. → Required anti-affinity, RF=3 only with 3 nodes.
- The worker joined over the Tailscale IP, contradicting decision 1. → Join over LAN IP.
- cert-manager PreSync jobs injecting a CA into Strimzi's secrets: fragile ordering. → Let Strimzi own its CAs.
- CI committing image tags to `main`. → Release by tag; Renovate bumps the manifest via PR.
- Sprawl (Vault, CNPG, Kafka Connect, Apicurio, Burrow, kafka-ui, Cruise Control UI, a Java twin of the Go service) without a write-up behind it. → Only what a must-ship needs. CloudNativePG and Kafka Connect come back in the pipeline phase because Must-ship 1 needs them; the rest stays out.

## Status

- 2026-11-07: plan written. Hardware being set up.
- 2026-11-11: roadmap revised to ~15 months: shorter Cassandra phase, KRaft moved to months 4–6, CKA optional, three must-ship write-ups defined.
- 2026-11-12: `stateful-lab` repository created to replace `nuc-test`: Ansible host prep, ArgoCD/Sealed Secrets/Tailscale/monitoring apps, policy tests, `kafka-probe` canary (unit + Kafka integration tests). Not yet applied to the nodes.
- 2026-11-13: rebuild made hands-off: unattended Ubuntu install (`hosts/autoinstall/`, tested in a VM with Ubuntu 26.04.1), Tailscale role, `reset.yaml`, tailnet policy in Git. Rebuild levels in the bootstrap runbook.
- 2026-11-16: all three machines (`nuc`, `gmktec-g3`, `gmktec-g10`) installed from `hosts/autoinstall/`, DHCP reservations on `192.168.1.0/24`. Topology decided: three k3s servers from day one; the 2→3 conversion runbook replaced by a node-replacement runbook.
- 2026-12-03: refocused on one end-to-end AI data platform (Postgres CDC → Kafka → embeddings → pgvector + Iceberg → LLM gateway → MCP agent). Must-ships are now the RAG pipeline, the LLM gateway and the MCP agent; KRaft moved to Month 3 and kept lean (no longer a must-ship); Cassandra reduced to a vector-search comparison (Month 8); CloudNativePG, Debezium, object storage and tracing added to the plan. No new apps in the repo yet: each arrives with its phase. Month 1 not yet applied to the nodes.
- 2026-12-04: added deletion propagation, hybrid search + reranking (and, if time, PII redaction and permission-aware retrieval) to the RAG phase; Month 8 became a "second index" migration (new embedding model + Cassandra comparison); prompt injection and durable agent state added to the MCP phase; optional Flink variant in Months 13–15; side tasks for ML fundamentals and the EU AI Act; table mapping each phase to the career plan. Later the same day: Python for all AI-side services, Go for infra tooling (decision 14); Python warm-up side task (`drill-report`) in Months 2–3.
- 2026-12-20: added `CLAUDE.md` (repo rules for Claude Code). Claude Code skills are written when their milestone comes: `run-drill` + `write-up` before the first drill, `add-component` with Strimzi, `new-service` after `drill-report`; `actionlint` + `zizmor` in Month 1.
- 2026-12-21: `make hosts` applied: three k3s servers (v1.36.6+k3s1) Ready on their LAN IPs, all on the tailnet. Wake-on-LAN enabled on all three (each woken once by magic packet); `bin/lab up|down` wakes and shuts down the lab.
- 2026-12-23: `nuc` reinstalled on its NVMe SSD: the first install had picked its 1 TB 5400 rpm HDD (largest disk), where etcd waited on I/O ~88% of the time and its API server timed out. Now 0.6% I/O pressure, etcd ready on all three servers. Autoinstall picks the largest SSD and fails without a DHCP lease; ArgoCD syncs from the public GitHub repo.
- 2026-12-23: bootstrap complete (runbook steps 1–7): ArgoCD syncs every app from GitHub, all Synced/Healthy; platform secrets sealed and the sealing key backed up offline; ArgoCD and Grafana reachable only over the tailnet. etcd scraped on all three servers, WAL fsync p99 4.0 / 7.9 / 6.4 ms (nuc / gmktec-g3 / gmktec-g10). Full `lab down` / `lab up` cycle: all three woke, API back ~20 s after boot, every app Healthy again.
- 2026-12-25: roadmap reordered and trimmed to ~13 months. The RAG pipeline is split so CDC → pgvector ships first and hybrid search and Iceberg follow; a short write-up every 6–8 weeks; the Cassandra 5 comparison shrinks to one section of the re-embedding write-up; Flink, fine-tuning and A2A dropped; the conference talk is optional.
