package main

import rego.v1

test_pinned_chart_passes if {
	count(deny) == 0 with input as {"helmCharts": [{"name": "a", "version": "1.2.3", "valuesFile": "values.yaml"}]}
}

test_unpinned_or_inline_chart_fails if {
	count(deny) == 1 with input as {"helmCharts": [{"name": "a", "valuesFile": "values.yaml"}]}
	count(deny) == 1 with input as {"helmCharts": [{"name": "a", "version": ">=1.0", "valuesFile": "values.yaml"}]}
	count(deny) == 1 with input as {"helmCharts": [{"name": "a", "version": "1.2.3", "valuesInline": {}}]}
}

test_plain_kustomization_passes if {
	count(deny) == 0 with input as {"resources": ["deployment.yaml"]}
}
