---
name: run-drill
description: Prepare, measure and record a failure drill on the lab (power off a server, lose etcd quorum, replace a node, later Kafka and pipeline failures). Use when the user wants to plan or run a drill, break something on purpose, or measure an outage or recovery time.
---

# Run a drill

**The user breaks things; you prepare, measure and record.** Never power off, drain, delete or restart anything yourself, even when a step is waiting for it. Restoring is the user's too, unless they ask you to do it.

The scenarios are in `docs/00-plan.md` (the first one under "Weeks 3–4: monitoring + first drill"). Read the scenario before planning.

## 1. Plan

Write the plan to `docs/drills/<YYYY-MM-DD>-<slug>/notes.md` and get the user's OK before anything is broken. For each step:

- **Question** it answers, and the **expected** result with a number, written down before the step runs.
- **Break**: the exact action, on which node. Pulling the plug (a crash) and `bin/lab down <host>` (a clean shutdown) are different tests: say which. With *Restore on AC power loss* on, a node boots as soon as it has power again.
- **Measure**: which numbers, from which source.
- **Restore**, and **stop if**: what ends the drill early.

Choose the node on purpose. Look up where things run:

```bash
mise exec -- kubectl --context stateful-lab -n monitoring get pods -o wide
```

- Prometheus keeps its data on one node's local volume. With that node off there are no metrics for the outage, only the probe. Keep it on whenever the numbers come from Prometheus, including as the survivor when two servers go down.
- Prometheus is also the only workload with a local volume so far. To see a pod pinned to a dead node, its node has to go down: make that a separate step, measured by the probe.
- A leader re-election happens only if the etcd leader goes down: `etcd_server_is_leader{job="kube-etcd"} == 1`.

## 2. Before each step

- `mise exec -- .claude/skills/verify/verify.sh` exits 0. Never start a step on a cluster that has not recovered from the last one.
- The laptop is on the home LAN and on power. The probe uses the LAN addresses, so Tailscale does not affect the numbers.
- Before a step that loses quorum or removes a node, there is a fresh etcd snapshot: `sudo k3s etcd-snapshot save --name pre-drill` on a healthy server. Ask before running it.

Start the probe in the background, with a new file for each step:

```bash
caffeinate -i .claude/skills/run-drill/probe.sh watch docs/drills/<drill>/<step>.csv
```

It reads one object from etcd through each server about once a second and prints every change. It refuses to start if no server answers. Let it record at least 30 s of normal operation, then tell the user it is ready and exactly what to do.

## 3. During the step

- Take times from the probe, not from when the user's message arrived.
- Watch with read-only commands. The kubeconfig points at `nuc`: when `nuc` is down, add `--server https://<node_ip>:6443` for a server that is up (addresses in `ansible/inventory/hosts.yaml`).
- Without quorum `kubectl` does not work at all. To show that pods still run, use `ssh lisek@<node_ip> sudo k3s crictl ps`.
- Pods on a dead node are evicted after about 5 minutes. If the step is about that, wait for it.
- Write down surprises as they happen, with the time. Do not fix them: a surprise is a result.
- Stop and tell the user if a server other than the intended ones fails, or recovery takes more than twice the expected time.

## 4. After the step

Stop the probe once `verify.sh` exits 0 again, then:

```bash
.claude/skills/run-drill/probe.sh report docs/drills/<drill>/<step>.csv
```

`CLUSTER` is the time when no server answered. A server that is up but has no quorum counts as down. Outages are accurate to about 3 s, so do not quote them more precisely.

Read the rest from Prometheus, with the end of the step as `at` and its length as the range:

```bash
at=<epoch seconds>
q=$(jq -rn --arg q '<promql>' '$q | @uri')
mise exec -- kubectl --context stateful-lab get --raw \
  "/api/v1/namespaces/monitoring/services/kps-prometheus:9090/proxy/api/v1/query?time=$at&query=$q" |
  jq -r '.data.result[] | "\(.metric.instance) \(.value[1])"'
```

| Number | PromQL (range: 10m as an example) |
|---|---|
| Leader changes | `increase(etcd_server_leader_changes_seen_total{job="kube-etcd"}[10m])` |
| etcd fsync p99, seconds | `histogram_quantile(0.99, rate(etcd_disk_wal_fsync_duration_seconds_bucket{job="kube-etcd"}[10m]))` |
| Share of time a target was up | `avg_over_time(up{job="kube-etcd"}[10m])` |

A node that was off has a gap in its series, not a zero. Report a gap as "no data". Once Kafka runs, `kafka-probe` adds lost records and latency.

## 5. Record

Complete `notes.md` while it is fresh. For each step: what was done and when, expected against measured, the source of each number, surprises, and what to change (a runbook fix, an alert, a config change). Mark anything not measured as "not measured"; never estimate it. Correct any runbook that was wrong.

The files are public: no secrets, tokens or tailnet name. Keep the CSV files next to the notes as evidence. The notes are the input for the write-up, not the write-up itself.

Finish by telling the user: the verdict, the key numbers against what was expected, and the follow-ups.
