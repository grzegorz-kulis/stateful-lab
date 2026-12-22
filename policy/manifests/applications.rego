package main

import rego.v1

# ArgoCD Applications track a branch or tag explicitly; HEAD silently follows
# whatever the default branch is.
deny contains msg if {
	input.kind == "Application"
	revision := object.get(input.spec.source, "targetRevision", "")
	revision in {"", "HEAD"}
	msg := sprintf("Application/%s: spec.source.targetRevision must be explicit, got %q", [input.metadata.name, revision])
}
