#!/usr/bin/env bash
# Time API outages during a drill, from the laptop, one server at a time.
#   probe.sh watch <file.csv>    sample every server until stopped
#   probe.sh report <file.csv>   print each outage and its duration
# Read-only. Each sample reads one object straight from etcd, which needs
# quorum, so a server that is up but has lost quorum counts as failing.
set -euo pipefail

usage() { echo "usage: probe.sh watch|report <file.csv>" >&2; exit 2; }
[[ $# -eq 2 ]] || usage
file=$2

# One "name url" line per server. The kubeconfig points at nuc only, so
# through it "nuc is off" and "the cluster is down" would look the same.
servers() {
  if [[ -n ${DRILL_SERVERS:-} ]]; then
    tr ' ' '\n' <<<"$DRILL_SERVERS" | tr '=' ' '
  else
    awk '/^ +[a-z0-9-]+:$/ { host = $1; sub(":", "", host) }
         $1 == "node_ip:" { print host, "https://" $2 ":6443" }' \
      "$(dirname "${BASH_SOURCE[0]}")/../../../ansible/inventory/hosts.yaml"
  fi
}

# read_etcd <url>: silent when it works, prints the reason when it does not.
read_etcd() {
  { "$kubectl" --kubeconfig "$kubeconfig" --server "$1" --request-timeout=2s \
    get --raw /api/v1/namespaces/kube-system </dev/null >/dev/null; } 2>&1
}

# sample <name> <url>: about one sample a second. A failing one takes up to
# the 2 s timeout, so an outage is measured to within about 3 s.
sample() {
  local name=$1 url=$2 last="" now state reason
  # $$ is the main script: stop with it, even if it was killed outright.
  while kill -0 $$ 2>/dev/null; do
    now=$(date +%s)
    if reason=$(read_etcd "$url"); then state=ok reason=""; else state=fail; fi
    echo "$now,$name,$state" >>"$file"
    [[ $state == "$last" ]] || echo "$(date +%H:%M:%S)  $name  $state  ${reason##*$'\n'}"
    last=$state
    sleep 1
  done
}

watch() {
  kubeconfig="${DRILL_KUBECONFIG:-$HOME/.kube/stateful-lab.yaml}"
  [[ -r $kubeconfig ]] || { echo "cannot read $kubeconfig" >&2; exit 2; }
  [[ ! -e $file ]] || { echo "$file exists: use a new file per step" >&2; exit 2; }
  # Not `mise exec -- probe.sh`: stopping mise would leave the probe running.
  kubectl=$(mise which kubectl)
  # A wrong kubeconfig or network looks just like an outage, so start only
  # when at least one server answers.
  local name url reason up=0
  while read -r name url; do
    if reason=$(read_etcd "$url"); then up=1; else echo "$name: $reason" >&2; fi
  done < <(servers)
  ((up)) || { echo "no server answers: fix that before the drill" >&2; exit 2; }
  mkdir -p "$(dirname "$file")"
  echo "time,server,state" >"$file"
  trap 'trap - EXIT; kill $(jobs -p) 2>/dev/null; exit 0' INT TERM EXIT
  while read -r name url; do
    sample "$name" "$url" &
  done < <(servers)
  wait
}

# An outage runs from the first failed sample to the next good one. "CLUSTER"
# is the time when no server answered.
report() {
  [[ -r $file ]] || { echo "cannot read $file" >&2; exit 2; }
  tail -n +2 "$file" | sort -s -t, -k1,1n | awk -F, '
    function close_outage(who, end) {
      print who, start[who], end, end - start[who]; delete start[who]
    }
    NR == 1 { first = $1 }
    {
      last = $1
      if (!($2 in state)) known++
      if (state[$2] == "fail") failing--
      state[$2] = $3
      if ($3 == "fail") failing++
      samples[$2]++
      if ($3 == "fail" && !($2 in start)) start[$2] = $1
      if ($3 == "ok" && ($2 in start)) close_outage($2, $1)
      if (failing == known && !("CLUSTER" in start)) start["CLUSTER"] = $1
      if (failing < known && ("CLUSTER" in start)) close_outage("CLUSTER", $1)
    }
    END {
      for (who in start) print who, start[who], "open", last - start[who]
      for (who in samples) print "samples", who, samples[who], last - first
    }' | while read -r who from to seconds; do
    if [[ $who == samples ]]; then
      echo "$from: $to samples over ${seconds}s"
    elif [[ $to == open ]]; then
      echo "$who  down since $(clock "$from"), still down after ${seconds}s"
    else
      echo "$who  down $(clock "$from") to $(clock "$to"), ${seconds}s"
    fi
  done
}

# BSD date (macOS) and GNU date take an epoch differently.
clock() { date -r "$1" +%H:%M:%S 2>/dev/null || date -d "@$1" +%H:%M:%S; }

case $1 in
  watch) watch ;;
  report) report ;;
  *) usage ;;
esac
