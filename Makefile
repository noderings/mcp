# mcp-noderings
.PHONY: all build test test-race test-it lint vuln fmt generate proto-sync helm-template helm-kubeconform run-stdio run-streamable-http run-streamable-http-oauth oauth-pkce run-sse clean

BACKEND_DIR ?= ../backend
GO ?= go
BUF ?= buf
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.1.0)
LDFLAGS ?= -s -w -X main.version=$(VERSION)
GOVULNCHECK_VERSION ?= v1.1.4
KUBECONFORM_VERSION ?= v0.6.7

all: fmt test build

build:
	$(GO) build -ldflags="$(LDFLAGS)" -o bin/mcp-noderings ./cmd/mcp-noderings

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

# Optional live gRPC tests. Skipped in CI unless NRMCP_IT=1.
# Requires TOKEN_FILE and NRMCP_BACKEND_GRPCADDRESS (see docs/mcp/configuration.md).
test-it:
	NRMCP_IT=1 $(GO) test ./internal/service -run TestLiveIdentityAndListOrganizations -count=1

lint:
	golangci-lint run ./...

vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './gen/*')
	$(GO) run golang.org/x/tools/cmd/goimports@latest -w $$(find . -name '*.go' -not -path './gen/*')

proto-sync:
	@./scripts/proto-sync.sh "$(BACKEND_DIR)"

generate:
	@./scripts/generate.sh

HELM_CI_VALUES := ./deploy/helm/noderings-mcp/values-ci.yaml
HELM_CHART := ./deploy/helm/noderings-mcp
HELM_TEST_DIGEST := sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
# OAuth render overrides: empty caller secret and org ID, https OAuth URLs.
HELM_OAUTH_SET := --set config.http.authMode=oauth \
	--set secrets.callerTokenSecretName= \
	--set config.backend.organizationID= \
	--set config.http.oauth.issuer=https://api.example.com \
	--set config.http.oauth.resource=https://mcp.example.com/mcp \
	--set config.http.oauth.jwksURL=https://api.example.com/.well-known/jwks.json

helm-template:
	helm template noderings-mcp $(HELM_CHART) -f $(HELM_CI_VALUES) >/dev/null
	helm template noderings-mcp $(HELM_CHART) -f $(HELM_CI_VALUES) --set replicaCount=2 --set sessionAffinity.enabled=true >/dev/null
	helm template noderings-mcp $(HELM_CHART) -f $(HELM_CI_VALUES) \
		--set ingress.enabled=true \
		--set networkPolicy.ingressFrom[0].namespaceSelector.matchLabels.name=ingress \
		--set ingress.hosts[0].host=mcp.example.com \
		--set ingress.hosts[0].paths[0].path=/mcp \
		--set ingress.hosts[0].paths[0].pathType=Prefix \
		--set ingress.tls[0].hosts[0]=mcp.example.com \
		--set ingress.tls[0].secretName=noderings-mcp-tls >/dev/null
	@# OAuth (opt-in): no caller secret, no pinned org; issuer/resource/jwksURL required.
	helm template noderings-mcp $(HELM_CHART) -f $(HELM_CI_VALUES) $(HELM_OAUTH_SET) >/dev/null
	@# Fail closed: oauth without issuer / resource / jwksURL, with a caller secret, or http issuer in production.
	@for k in issuer resource jwksURL; do \
		if helm template noderings-mcp $(HELM_CHART) -f $(HELM_CI_VALUES) $(HELM_OAUTH_SET) --set config.http.oauth.$$k= >/dev/null 2>&1; then \
			echo "expected helm template to fail without config.http.oauth.$$k"; exit 1; \
		fi; \
	done
	@if helm template noderings-mcp $(HELM_CHART) -f $(HELM_CI_VALUES) $(HELM_OAUTH_SET) --set secrets.callerTokenSecretName=noderings-mcp-caller-token >/dev/null 2>&1; then \
		echo "expected helm template to fail: oauth with callerTokenSecretName"; exit 1; \
	fi
	@if helm template noderings-mcp $(HELM_CHART) -f $(HELM_CI_VALUES) --set secrets.backendTokenSecretName= $(HELM_OAUTH_SET) >/dev/null 2>&1; then \
		echo "expected helm template to fail: oauth without backendTokenSecretName"; exit 1; \
	fi
	@if helm template noderings-mcp $(HELM_CHART) -f $(HELM_CI_VALUES) $(HELM_OAUTH_SET) --set config.backend.tlsInsecure=true >/dev/null 2>&1; then \
		echo "expected helm template to fail: oauth with tlsInsecure"; exit 1; \
	fi
	@if helm template noderings-mcp $(HELM_CHART) -f $(HELM_CI_VALUES) $(HELM_OAUTH_SET) --set config.http.oauth.jwksInsecureSkipVerify=true >/dev/null 2>&1; then \
		echo "expected helm template to fail: oauth with jwksInsecureSkipVerify"; exit 1; \
	fi
	@if [ -f ../helm-charts/apps/noderings-mcp/Chart.yaml ]; then \
		helm template noderings-mcp ../helm-charts/apps/noderings-mcp -f $(HELM_CI_VALUES) >/dev/null; \
		helm template noderings-mcp ../helm-charts/apps/noderings-mcp \
			-f ../helm-charts/apps/noderings-mcp/values-production.yaml \
			-f $(HELM_CI_VALUES) \
			--set image.digest=$(HELM_TEST_DIGEST) >/dev/null; \
		helm template noderings-mcp ../helm-charts/apps/noderings-mcp \
			-f ../helm-charts/apps/noderings-mcp/values-production.yaml \
			-f $(HELM_CI_VALUES) $(HELM_OAUTH_SET) \
			--set config.http.oauth.issuer=https://api.example.com \
			--set config.http.oauth.resource=https://mcp.example.com/mcp \
			--set image.digest=$(HELM_TEST_DIGEST) >/dev/null; \
		if helm template noderings-mcp ../helm-charts/apps/noderings-mcp \
			-f ../helm-charts/apps/noderings-mcp/values-production.yaml \
			-f $(HELM_CI_VALUES) $(HELM_OAUTH_SET) \
			--set config.http.oauth.issuer=http://api.example.com \
			--set image.digest=$(HELM_TEST_DIGEST) >/dev/null 2>&1; then \
			echo "expected production oauth with http issuer to fail"; exit 1; \
		fi; \
	fi

helm-kubeconform: helm-template
	helm template noderings-mcp $(HELM_CHART) -f $(HELM_CI_VALUES) | \
		$(GO) run github.com/yannh/kubeconform/cmd/kubeconform@$(KUBECONFORM_VERSION) -strict -ignore-missing-schemas
	helm template noderings-mcp $(HELM_CHART) -f $(HELM_CI_VALUES) $(HELM_OAUTH_SET) | \
		$(GO) run github.com/yannh/kubeconform/cmd/kubeconform@$(KUBECONFORM_VERSION) -strict -ignore-missing-schemas

run-stdio:
	$(GO) run -ldflags="$(LDFLAGS)" ./cmd/mcp-noderings -t stdio

# HTTP run targets require NRMCP_HTTP_SERVERAUTHTOKEN (or --server-auth-token), including loopback.
run-streamable-http:
	$(GO) run -ldflags="$(LDFLAGS)" ./cmd/mcp-noderings -t streamable-http --address localhost:8000 --endpoint-path /mcp

# OAuth mode (no shared bearer). Requires TOKEN_FILE / NRMCP_BACKEND_TOKENFILE (runtime SA),
# issuer JWKS reachable, and NRMCP_HTTP_OAUTH_* (defaults match make dev).
run-streamable-http-oauth:
	NRMCP_HTTP_AUTHMODE=oauth \
	NRMCP_HTTP_OAUTH_ISSUER=$${NRMCP_HTTP_OAUTH_ISSUER:-http://127.0.0.1:20000} \
	NRMCP_HTTP_OAUTH_RESOURCE=$${NRMCP_HTTP_OAUTH_RESOURCE:-http://127.0.0.1:8000/mcp} \
	NRMCP_HTTP_OAUTH_JWKSURL=$${NRMCP_HTTP_OAUTH_JWKSURL:-http://127.0.0.1:20000/oauth/jwks} \
	NRMCP_BACKEND_GRPCADDRESS=$${NRMCP_BACKEND_GRPCADDRESS:-127.0.0.1:10000} \
	$(GO) run -ldflags="$(LDFLAGS)" ./cmd/mcp-noderings -t streamable-http --address 127.0.0.1:8000 --endpoint-path /mcp

# make dev uses the script default issuer (http://127.0.0.1:20000).
# Tilt: ISSUER=https://<public-host>:20000 RESOURCE=http://<public-host>:8000/mcp
# AUTH_TOKEN=... ORG_ID=... [EXPECT_ORG_TYPE=client|provider] make oauth-pkce
oauth-pkce:
	bash ./scripts/oauth-pkce-devenv.sh

run-sse:
	$(GO) run -ldflags="$(LDFLAGS)" ./cmd/mcp-noderings -t sse --address localhost:8000 --endpoint-path /mcp

clean:
	rm -rf bin/
