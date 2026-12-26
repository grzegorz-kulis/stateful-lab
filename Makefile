# Every check CI runs, runnable locally. Tools come from mise.toml
# (`mise install`); run targets as `mise exec -- make <target>` or with mise
# activated in your shell.
SHELL := bash
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := ci

APPS     := $(notdir $(wildcard apps/*))
RENDER   := .render
PROBE    := services/kafka-probe
K8S_VER  := 1.36.0
# Core schemas for the cluster's Kubernetes minor, CRD schemas from the
# community catalog (ArgoCD, Prometheus Operator, SealedSecrets, ...).
SCHEMAS  := -schema-location default \
            -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json'

.PHONY: ci lint validate policy test test-integration render secrets clean \
        collections hosts kubeconfig bootstrap reset wake shutdown

ci: lint validate policy test secrets

## render: what ArgoCD will apply, one file per app (+ the cluster's Applications)
render:
	@rm -rf $(RENDER) && mkdir -p $(RENDER)
	@for app in $(APPS); do \
	  kustomize build --enable-helm apps/$$app > $(RENDER)/$$app.yaml; \
	done
	@shopt -s nullglob; for f in clusters/homelab/*.yaml clusters/homelab/secrets/*.yaml; do \
	  echo '---'; cat $$f; \
	done > $(RENDER)/clusters.yaml
	@echo "rendered: $(APPS) clusters"

## validate: schema-check every rendered manifest. CRDs are skipped: they come
## verbatim from upstream charts and the schema repo has no strict CRD schema.
validate: render
	kubeconform -strict -summary -kubernetes-version $(K8S_VER) -skip CustomResourceDefinition $(SCHEMAS) $(RENDER)/*.yaml

## policy: rego unit tests, then the policies against the repo
policy: render
	@for p in policy/*/; do conftest verify --no-color -p $$p; done
	conftest test --no-color -p policy/manifests $(RENDER)/*.yaml
	conftest test --no-color -p policy/kustomize apps/*/kustomization.yaml
	conftest test --no-color -p policy/autoinstall --parser yaml hosts/autoinstall/user-data
	conftest test --no-color -p policy/sources $$(git ls-files --cached --others --exclude-standard 'apps/*.yaml' 'clusters/*.yaml')

lint:
	yamllint --strict .
	shellcheck bootstrap/*.sh bin/lab .claude/skills/*/*.sh
	cd ansible && ansible-galaxy collection install -r requirements.yaml >/dev/null && ansible-playbook --syntax-check site.yaml kubeconfig.yaml reset.yaml wake.yaml shutdown.yaml >/dev/null && ansible-lint
	cd $(PROBE) && golangci-lint run --build-tags integration ./...
	conftest fmt --check policy

test:
	cd $(PROBE) && go test -race -count=1 ./...

## test-integration: needs Docker (starts a Kafka container)
test-integration:
	cd $(PROBE) && go test -race -count=1 -tags integration ./...

secrets:
	gitleaks git --no-banner --redact .

clean:
	rm -rf $(RENDER)

# Rebuild entry points (docs/runbooks/bootstrap.md). These act on the real
# nodes and cluster; nothing above does.

collections:
	cd ansible && ansible-galaxy collection install -r requirements.yaml >/dev/null

## hosts: host prep, Tailscale, k3s; idempotent. A new host needs TS_AUTHKEY.
hosts: collections
	cd ansible && ansible-playbook site.yaml

## kubeconfig: ~/.kube/stateful-lab.yaml, API server over the tailnet
kubeconfig: collections
	cd ansible && ansible-playbook kubeconfig.yaml

## bootstrap: ArgoCD, which then syncs everything in clusters/homelab
bootstrap:
	KUBECONFIG=$(HOME)/.kube/stateful-lab.yaml bootstrap/bootstrap.sh stateful-lab

## wake: power on every node, or one: make wake HOST=nuc (Wake-on-LAN; run
## from the home LAN). bin/lab wraps wake and shutdown.
wake: collections
	cd ansible && ansible-playbook wake.yaml $(if $(HOST),-l $(HOST))

## shutdown: power off every node, or one: make shutdown HOST=nuc
shutdown: collections
	cd ansible && ansible-playbook shutdown.yaml $(if $(HOST),-l $(HOST))

## reset: delete the cluster and all its data: make reset CONFIRM=stateful-lab
reset: collections
	cd ansible && ansible-playbook reset.yaml -e reset_confirm=$(CONFIRM)
