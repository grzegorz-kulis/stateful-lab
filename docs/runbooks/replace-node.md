# Replace a node (reinstall one server)

For a dead disk, new hardware, or the drill: reinstall one machine and rejoin
it while the other two keep the cluster running. Time each step and keep
notes for the write-up.

**While the node is out, etcd has 2 members and needs both** (quorum of 2 is
2). Do not reboot or touch the other servers until step 5 is done.

`X` below is the node being replaced, `Y` any healthy server.

## 1. Snapshot etcd

```bash
ssh lisek@<Y's node_ip> sudo k3s etcd-snapshot save --name pre-replace-X
```

## 2. Remove X from the cluster

```bash
kubectl drain X --ignore-daemonsets --delete-emptydir-data   # skip if X is already dead
kubectl delete node X                                         # k3s also removes X's etcd member
kubectl get nodes -l node-role.kubernetes.io/etcd=true        # 2 nodes left
```

Pods with local-path volumes on X lose them: their PVCs stay bound to X and
the pods stay Pending until X is back (or the PVC is deleted, for workloads
that rebuild from replicas, like Kafka and Cassandra).

In the Tailscale admin console, delete the `X` device.

## 3. Reinstall X

[Bootstrap](bootstrap.md), step 2, on X only. Then on the laptop:

```bash
ssh-keygen -R <X's node_ip>
```

If X has another disk with an old install, the firmware may keep booting it:
`ssh X` then shows the old hostname instead of `localhost`. From the old
system, put the new entry first (`sudo efibootmgr` lists them; the new one
points at the SSD's partition) with `sudo efibootmgr -o <new>,<old>` and
reboot. Once `/` is on the SSD, wipe the old disk and drop its entry:
`sudo wipefs -a /dev/<old disk>` and `sudo efibootmgr -b <old> -B`.

## 4. Rejoin

```bash
cd ansible
TS_AUTHKEY=tskey-auth-… mise exec -- ansible-playbook site.yaml --limit X
```

If X is the **first** host in `k3s_servers` (`nuc`), it must join through
another server instead of creating a new cluster:

```bash
TS_AUTHKEY=tskey-auth-… mise exec -- ansible-playbook site.yaml --limit nuc -e k3s_first_server=Y
```

Without that the play stops: "has no etcd data but other servers do".

## 5. Verify

```bash
kubectl get nodes -l node-role.kubernetes.io/etcd=true   # 3 nodes, all Ready
```

Grafana etcd dashboard: 3 members, one leader, `etcd_server_has_leader == 1`
on all. Pending pods from step 2 start again on X.

If X was `nuc` and you are away from home, `~/.kube/stateful-lab.yaml` points
at `nuc`; while it was down, switch its `server:` to Y's Tailscale name.
