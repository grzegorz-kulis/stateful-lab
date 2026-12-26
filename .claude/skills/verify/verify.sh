#!/usr/bin/env bash
# Read-only health check of the running lab: nodes, ArgoCD, pods, metrics, etcd.
# Exit code: 0 all checks pass, 1 a check failed, 2 the cluster is unreachable.
# shellcheck disable=SC2329  # the check functions are called through check()
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../../.."
export KUBECONFIG="${VERIFY_KUBECONFIG:-$HOME/.kube/stateful-lab.yaml}"
# Every lab host is an etcd member, so one number covers nodes and etcd.
expected="${VERIFY_NODES:-$(grep -cE '^ +node_ip:' ansible/inventory/hosts.yaml)}"
failed=0

k() { kubectl --request-timeout=15s "$@"; }

# check <name> <command...>: the command prints one line per problem, so no
# output is a pass. A command that breaks is a failure, never a pass. `set -e`
# is off inside these commands, so each must end in the pipeline that can fail.
check() {
  local name=$1 out
  shift
  out=$("$@" 2>&1) || out="check could not run: $out"
  if [[ -z $out ]]; then
    echo "PASS  $name"
  else
    echo "FAIL  $name"
    while IFS= read -r line; do echo "        $line"; done <<<"$out"
    failed=1
  fi
}

nodes_ready() {
  k get nodes -o json | jq -r --argjson want "$expected" '
    (.items[]
      | select(any(.status.conditions[]?; .type == "Ready" and .status == "True") | not)
      | "\(.metadata.name) is not Ready"),
    (.items | length | select(. != $want) | "found \(.) nodes, expected \($want)")'
}

apps_synced() {
  local head
  head=$(git ls-remote origin refs/heads/main | cut -f1)
  [[ -n $head ]] || { echo "cannot read origin/main"; return 1; }
  k -n argocd get applications.argoproj.io -o json | jq -r --arg head "$head" '
    (.items | select(length == 0) | "no Applications found"),
    (.items[]
      | .status.sync as $sync | .status.health.status as $health
      | select($sync.status != "Synced" or $health != "Healthy" or $sync.revision != $head)
      | "\(.metadata.name): \($sync.status // "sync unknown"), \($health // "health unknown"), "
        + "at \(($sync.revision // "none")[:7]), main is \($head[:7])")'
}

pods_ready() {
  k get pods -A -o json | jq -r '
    .items[]
    | select(.status.phase != "Succeeded")
    | select(any(.status.conditions[]?; .type == "Ready" and .status == "True") | not)
    | ([.status.containerStatuses[]?.state.waiting.reason // empty] | first) as $reason
    | "\(.metadata.namespace)/\(.metadata.name): \($reason // .status.phase)"'
}

service_get() { k get --raw "/api/v1/namespaces/monitoring/services/$1/proxy$2"; }

grafana_ok() {
  service_get kps-grafana:80 /api/health |
    jq -r 'select(.database != "ok") | "database: \(.database)"'
}

prometheus_ok() { service_get kps-prometheus:9090 /-/ready >/dev/null; }

# query <promql>: one "labels value" line per series.
query() {
  local q
  q=$(jq -rn --arg q "$1" '$q | @uri')
  service_get kps-prometheus:9090 "/api/v1/query?query=$q" | jq -r '
    .data.result[]
    | "\(.metric | del(.__name__) | to_entries | map("\(.key)=\(.value)") | join(",")) \(.value[1])"'
}

has_data() { query "absent($1)" | sed "s/.*/no series for $1/"; }

# on_every_member <promql>: the query must return one series per etcd member.
on_every_member() {
  query "(count($1) or vector(0)) != $expected" | sed "s/^ */expected $expected, found /"
}

if ! err=$(k get --raw /readyz 2>&1 >/dev/null); then
  echo "UNREACHABLE  $(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}'): $err"
  exit 2
fi

check "$expected node(s) Ready" nodes_ready
check "ArgoCD apps Synced and Healthy at origin/main" apps_synced
check "all pods Ready" pods_ready
check "Grafana answers" grafana_ok
# Everything below reads Prometheus; without it there is only one problem.
check "Prometheus answers" prometheus_ok
prometheus_ok 2>/dev/null || exit 1

check "all scrape targets up" query 'up == 0'
# A job that was never discovered has no `up` series at all, so its dashboard
# is empty while every known target looks fine. Check the data itself.
for series in \
  "node dashboards:node_memory_MemAvailable_bytes" \
  "cluster dashboards (objects):kube_pod_info" \
  "cluster dashboards (usage):container_memory_working_set_bytes" \
  "API server dashboard:apiserver_request_total" \
  "etcd dashboard:etcd_server_has_leader"; do
  check "data for ${series%%:*}" has_data "${series##*:}"
done

check "every etcd member has a leader" on_every_member 'etcd_server_has_leader{job="kube-etcd"} == 1'
# Limit from docs/00-plan.md, decision 2. The first query catches missing data,
# which would otherwise pass the second.
p99='histogram_quantile(0.99, rate(etcd_disk_wal_fsync_duration_seconds_bucket{job="kube-etcd"}[5m]))'
check "etcd fsync latency measured on every member" on_every_member "$p99 >= 0"
check "etcd fsync p99 under 10 ms" query "$p99 >= 0.01"

check "no warning or critical alerts firing" query \
  'ALERTS{alertstate="firing", severity=~"warning|critical"}'

exit "$failed"
