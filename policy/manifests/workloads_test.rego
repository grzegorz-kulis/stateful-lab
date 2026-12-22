package main

import rego.v1

deployment(image, labels, resources, security) := {
	"kind": "Deployment",
	"metadata": {"name": "d", "labels": labels},
	"spec": {"template": {"spec": {
		"securityContext": security,
		"containers": [{"name": "c", "image": image, "resources": resources}],
	}}},
}

sized := {"requests": {"memory": "32Mi"}, "limits": {"memory": "64Mi"}}

our_labels := {"app.kubernetes.io/part-of": "stateful-lab"}

test_pinned_images_pass if {
	count(deny) == 0 with input as deployment("ghcr.io/x/probe:0.1.0", {}, {}, {})
	count(deny) == 0 with input as deployment("localhost:5000/x/probe:1.2", {}, {}, {})
	count(deny) == 0 with input as deployment("x@sha256:abc", {}, {}, {})
}

test_unpinned_images_fail if {
	count(deny) == 1 with input as deployment("ghcr.io/x/probe", {}, {}, {})
	count(deny) == 1 with input as deployment("ghcr.io/x/probe:latest", {}, {}, {})
	count(deny) == 1 with input as deployment("localhost:5000/x/probe", {}, {}, {})
}

test_our_workloads_must_be_sized_and_non_root if {
	count(deny) == 0 with input as deployment("p:1", our_labels, sized, {"runAsNonRoot": true})
	count(deny) == 2 with input as deployment("p:1", our_labels, {}, {"runAsNonRoot": true})
	count(deny) == 1 with input as deployment("p:1", our_labels, sized, {})
}

test_third_party_workloads_are_not_held_to_our_rules if {
	count(deny) == 0 with input as deployment("p:1", {}, {}, {})
}

test_cronjob_images_checked if {
	count(deny) == 1 with input as {
		"kind": "CronJob", "metadata": {"name": "c"},
		"spec": {"jobTemplate": {"spec": {"template": {"spec": {"containers": [{"name": "c", "image": "busybox"}]}}}}},
	}
}

test_application_revision if {
	count(deny) == 0 with input as {"kind": "Application", "metadata": {"name": "a"}, "spec": {"source": {"targetRevision": "main"}}}
	count(deny) == 1 with input as {"kind": "Application", "metadata": {"name": "a"}, "spec": {"source": {"targetRevision": "HEAD"}}}
	count(deny) == 1 with input as {"kind": "Application", "metadata": {"name": "a"}, "spec": {"source": {}}}
}
