# Rules for rendered manifests (what ArgoCD applies).
package main

import rego.v1

pod_spec := input.spec.template.spec if input.kind in {"Deployment", "StatefulSet", "DaemonSet", "Job"}

pod_spec := input.spec.jobTemplate.spec.template.spec if input.kind == "CronJob"

pod_spec := input.spec if input.kind == "Pod"

containers contains c if some c in pod_spec.containers

containers contains c if some c in pod_spec.initContainers

# Upgrades are deliberate: every image names a version.
deny contains msg if {
	some c in containers
	not pinned(c.image)
	msg := sprintf("%s/%s: container %q image %q must be pinned to a tag or digest (not latest)", [input.kind, input.metadata.name, c.name, c.image])
}

pinned(image) if contains(image, "@sha256:")

pinned(image) if {
	not contains(image, "@")
	parts := split(image, "/")
	tag := split(parts[count(parts) - 1], ":")
	count(tag) == 2
	tag[1] != "latest"
}

ours if input.metadata.labels["app.kubernetes.io/part-of"] == "stateful-lab"

# Our own workloads are sized and hardened explicitly; third-party charts are
# sized through their values instead.
deny contains msg if {
	ours
	some c in containers
	some field in ["requests", "limits"]
	not c.resources[field].memory
	msg := sprintf("%s/%s: container %q must set resources.%s.memory", [input.kind, input.metadata.name, c.name, field])
}

deny contains msg if {
	ours
	pod_spec
	not pod_spec.securityContext.runAsNonRoot
	msg := sprintf("%s/%s: must set securityContext.runAsNonRoot", [input.kind, input.metadata.name])
}
