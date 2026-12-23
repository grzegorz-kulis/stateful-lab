# Bootstrap and rebuild the cluster

From blank machines to a GitOps-managed cluster, and back again at will.
Run everything from the laptop, in the repo root, with the pinned tools
(`mise install`, then `mise exec -- make …` or mise activated in the shell).

## Pick the level

| You want to… | Do | Data kept |
|---|---|---|
| Undo drift in apps | Nothing: ArgoCD self-heals. Force it with a sync in the UI | All |
| Rebuild k3s, keep the OS | `make reset CONFIRM=stateful-lab`, then steps 3–6 | None in the cluster |
| Reinstall one machine | [Replace a node](replace-node.md) | None on that machine |
| Start from zero | Steps 1–6 | Only Git and your offline sealing key |

Everything in the cluster comes back from Git. Data on local volumes (Kafka,
Postgres, Prometheus) does not until backups exist (Postgres, pipeline phase).

## 1. One-time setup (survives every rebuild)

Done once; a rebuild skips this step.

- **Router:** a DHCP reservation per machine, matching `node_ip` in
  `ansible/inventory/hosts.yaml`.
- **BIOS:** boot from USB allowed; *Restore on AC power loss: on*, so the
  power-loss drill brings nodes back by itself. *Wake on LAN: on* (and any
  ErP/Deep Sleep option off), so `make wake` can power the lab on.
- **Tailnet DNS settings:** MagicDNS and HTTPS certificates enabled. The
  ArgoCD and Grafana ingresses need both for `https://argocd.<tailnet>.ts.net`.
- **Tailnet policy:** export the current policy from the admin console
  (*Access controls*), merge anything you still need into
  `tailnet/policy.hujson`. From the first merge to `main`, the repo owns it.
- **Policy deploys:** in the admin console create a *Trust credential* of type
  OpenID Connect: issuer GitHub, subject
  `repo:grzegorz-kulis@122867318/stateful-lab@1507834346:*`, scope *Policy file*
  (write). The repo uses GitHub's immutable subject (owner and repo IDs): check
  the prefix with `gh api repos/grzegorz-kulis/stateful-lab/actions/oidc/customization/sub`. Add its client ID and audience, and the tailnet
  name, as GitHub repository **variables** (not secrets):
  `TS_POLICY_CLIENT_ID`, `TS_POLICY_AUDIENCE`, `TS_TAILNET`. The `tailnet`
  workflow is skipped until they exist.
- **Operator credential:** an OAuth client with scopes *Devices Core* and
  *Auth Keys* (write), tag `tag:k8s-operator`. Its ID and secret are sealed
  into Git in step 5 and survive rebuilds there.
- **This repo** pushed to GitHub (ArgoCD pulls `main`).

## 2. Install Ubuntu (per machine, unattended)

Two USB sticks:

1. **Installer:** the current Ubuntu Server LTS ISO, written with
   `sudo dd if=ubuntu-…-live-server-amd64.iso of=/dev/rdiskN bs=4m`
   (`diskutil list` to find N; double-check it).
2. **CIDATA:** any small stick, formatted FAT with the volume label `CIDATA`,
   holding the two files from `hosts/autoinstall/`:

   ```bash
   diskutil eraseDisk FAT32 CIDATA MBRFormat /dev/diskM    # the small stick
   cp hosts/autoinstall/user-data hosts/autoinstall/meta-data /Volumes/CIDATA/
   ```

Both sticks are reusable for every machine and every rebuild. On each machine:
plug both in, boot from the installer (F10/F12/F7 boot menu), answer **yes** at
`Continue with autoinstall?` (the only prompt; it wipes the largest SSD, never a spinning disk).
About 10 minutes later the machine powers off. Unplug the sticks, power on.

The result: user `lisek`, key-only SSH with the keys from
`github.com/grzegorz-kulis.keys`, passwordless sudo, no swap. Hostname,
Tailscale and everything else is step 3.

Reinstalling a machine that was on the tailnet: delete its old device in the
admin console first, or the new one registers as `nuc-1`. If the host key
changed, `ssh-keygen -R <node_ip>`.

## 3. Hosts and k3s

Create an auth key in the admin console (*Settings → Keys*): reusable, tagged
`tag:lab-node`, short expiry. It is only needed while a host is not yet on the
tailnet; on an existing host it is not read.

```bash
export TS_AUTHKEY=tskey-auth-…      # only for new hosts; never written to disk on the laptop
make hosts                          # idempotent; re-run any time
make kubeconfig                     # writes ~/.kube/stateful-lab.yaml
export KUBECONFIG=~/.kube/stateful-lab.yaml
kubectl get nodes -o wide           # INTERNAL-IP must be the LAN addresses
```

Ansible connects over the LAN. Away from home, `export LAB_VIA_TAILNET=1` to
use the MagicDNS names (hosts already on the tailnet only).

## 4. Restore the sealing key (rebuild only)

Skip on a first install. On a rebuild, restore the key **before** ArgoCD
starts the sealed-secrets controller, so every SealedSecret in Git decrypts:

```bash
kubectl apply -f ~/Secure/stateful-lab-sealing-key.yaml   # namespace kube-system
```

Then skip step 6: the secrets in `clusters/homelab/secrets/` are already valid.

## 5. ArgoCD

```bash
make bootstrap
kubectl -n argocd get applications -w
```

ArgoCD installs itself from `apps/argocd`, then syncs `clusters/homelab/` in
wave order: sealed-secrets → secrets → argocd → tailscale-operator →
monitoring. Until step 6 the Tailscale operator and Grafana stay unhealthy:
their secrets do not exist yet.

On a rebuild the operator registers its ingresses again: delete the old
`argocd` and `grafana` devices in the admin console if they still exist.

## 6. Seal the platform secrets (first install only)

```bash
kubectl -n kube-system rollout status deploy/sealed-secrets-controller
bootstrap/seal-secrets.sh stateful-lab     # prompts for the OAuth client
git add clusters/homelab/secrets && git commit -m "feat: seal platform secrets" && git push
```

Store the printed Grafana password in your password manager.

### Back up the sealing key (first install, and after any key rotation)

Without this key a rebuilt cluster cannot decrypt anything in Git.

```bash
kubectl -n kube-system get secret -l sealedsecrets.bitnami.com/sealed-secrets-key -o yaml \
  > ~/Secure/stateful-lab-sealing-key.yaml
```

Keep it outside the repo (`*sealing-key*` is git-ignored as a safety net) in a
password manager or offline storage. Test the restore once (step 4 on a k3d
cluster) before relying on it.

## 7. Verify

- `https://argocd.<tailnet>.ts.net`: every Application Synced/Healthy. Initial
  admin password: `kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d`;
  change it, then delete that secret.
- `https://grafana.<tailnet>.ts.net`: node, cluster and etcd dashboards have data.
