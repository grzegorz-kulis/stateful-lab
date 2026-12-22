# Rules for every YAML file authored in this repo (public: never secrets).
package main

import rego.v1

deny contains msg if {
	input.kind == "Secret"
	msg := sprintf("Secret/%s: plaintext Secrets are not allowed in Git; use bootstrap/seal-secrets.sh to create a SealedSecret", [input.metadata.name])
}
