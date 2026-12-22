# Rules for apps/*/kustomization.yaml.
package main

import rego.v1

deny contains msg if {
	some chart in input.helmCharts
	not regex.match(`^v?[0-9]+\.[0-9]+\.[0-9]+`, object.get(chart, "version", ""))
	msg := sprintf("helmCharts %q must pin an exact version, got %q", [chart.name, object.get(chart, "version", "")])
}

deny contains msg if {
	some chart in input.helmCharts
	not chart.valuesFile
	msg := sprintf("helmCharts %q: put values in a valuesFile so they are reviewed as YAML, not inline", [chart.name])
}
