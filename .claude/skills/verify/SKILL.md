---
name: verify
description: Check that a change to this repo works, in CI terms and on the running cluster (nodes, ArgoCD, pods, etcd, metrics behind the Grafana dashboards). Use after changing apps, clusters, ansible, bootstrap or services, after a merge to main, after `lab up` or a playbook run, and whenever the user asks to check, verify or confirm the state of the lab.
---

# Verify

Check the result yourself and report evidence. Do not ask the user to look at something you can query.

## 1. The change, before it is merged

Run `mise exec -- make ci`. If `services/kafka-probe` changed, also run `mise exec -- make test-integration` (needs Docker).

## 2. The cluster, after it is applied

ArgoCD deploys `main`, so an unmerged app change is not on the cluster yet: say so instead of reporting the cluster check as proof of it.

```bash
mise exec -- .claude/skills/verify/verify.sh
```

It is read-only and prints PASS or FAIL per check, with the reason under each FAIL.

- **Exit 0**: every check passed.
- **Exit 1**: look into each FAIL with read-only `kubectl get/describe/logs`, find the cause and propose a fix as a commit. After a merge or `lab up`, first allow for settling: ArgoCD polls Git about every 3 minutes, and latency and alerts look back over several minutes. Rerun for up to 10 minutes, then treat what is left as real.
- **Exit 2**: the API did not answer. The lab is often powered off on purpose, so say it is unreachable and ask before running `lab up`. The kubeconfig points at `nuc` over the tailnet: if only `nuc` is down, or Tailscale is off on the laptop, the cluster may still be healthy.

## 3. What the script does not cover

Check these as well when the change touches them:

- **A new component**: that it does its job, not only that its pods are Ready. Query its own metrics or endpoint, and add its dashboard's key metric to the list in `verify.sh`.
- **Ingress or tailnet**: `https://argocd.<tailnet>.ts.net` and `https://grafana.<tailnet>.ts.net` answer from the laptop.
- **A dashboard**: open it in the browser. The script checks that the data exists, not that the panels draw it.

## Report

Lead with the verdict, then what was checked with the numbers that matter, then what was not checked and why. Never change a limit or drop a check to get a PASS.
