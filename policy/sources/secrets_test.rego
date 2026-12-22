package main

import rego.v1

test_secret_rejected if {
	count(deny) == 1 with input as {"kind": "Secret", "metadata": {"name": "s"}}
}

test_sealed_secret_allowed if {
	count(deny) == 0 with input as {"kind": "SealedSecret", "metadata": {"name": "s"}}
}
