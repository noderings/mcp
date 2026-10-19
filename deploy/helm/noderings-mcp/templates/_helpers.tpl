{{- define "noderings-mcp.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "noderings-mcp.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "noderings-mcp.labels" -}}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version | replace "+" "_" }}
app.kubernetes.io/name: {{ include "noderings-mcp.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "noderings-mcp.selectorLabels" -}}
app.kubernetes.io/name: {{ include "noderings-mcp.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "noderings-mcp.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "noderings-mcp.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{- define "noderings-mcp.image" -}}
{{- if and .Values.production (not .Values.image.digest) -}}
{{- fail "production overlay requires image.digest (sha256:<hex>)" -}}
{{- end -}}
{{- if and .Values.image.digest (not (hasPrefix "sha256:" .Values.image.digest)) -}}
{{- fail "image.digest must be sha256:<hex>" -}}
{{- end -}}
{{- if .Values.image.digest -}}
{{- printf "%s@%s" .Values.image.repository .Values.image.digest -}}
{{- else -}}
{{- printf "%s:%s" .Values.image.repository .Values.image.tag -}}
{{- end -}}
{{- end -}}

{{- define "noderings-mcp.authMode" -}}
{{- $mode := .Values.config.http.authMode | default "shared-bearer" | toString -}}
{{- if not (or (eq $mode "shared-bearer") (eq $mode "oauth")) -}}
{{- fail "config.http.authMode must be shared-bearer or oauth" -}}
{{- end -}}
{{- $mode -}}
{{- end -}}

{{- define "noderings-mcp.requireHTTPSecrets" -}}
{{- if not .Values.secrets.backendTokenSecretName -}}
{{- fail "secrets.backendTokenSecretName is required (Noderings SA JWT Secret; do not inline TOKEN)" -}}
{{- end -}}
{{- $t := .Values.config.transport | toString -}}
{{- if or (eq $t "streamable-http") (eq $t "sse") -}}
{{- if eq (include "noderings-mcp.authMode" .) "oauth" -}}
{{- $o := .Values.config.http.oauth | default dict -}}
{{- if not $o.issuer -}}
{{- fail "config.http.oauth.issuer is required when authMode is oauth" -}}
{{- end -}}
{{- if not $o.resource -}}
{{- fail "config.http.oauth.resource is required when authMode is oauth" -}}
{{- end -}}
{{- if not $o.jwksURL -}}
{{- fail "config.http.oauth.jwksURL is required when authMode is oauth" -}}
{{- end -}}
{{- if .Values.secrets.callerTokenSecretName -}}
{{- fail "secrets.callerTokenSecretName must be empty when authMode is oauth (shared bearer and OAuth are mutually exclusive)" -}}
{{- end -}}
{{- if $o.jwksInsecureSkipVerify -}}
{{- fail "config.http.oauth.jwksInsecureSkipVerify is not allowed in-cluster (Tilt-only; use a trusted issuer cert)" -}}
{{- end -}}
{{- if .Values.production -}}
{{- range (list $o.issuer $o.resource) -}}
{{- if not (hasPrefix "https://" .) -}}
{{- fail "production overlay requires https:// for config.http.oauth.issuer and resource (jwksURL may be an in-cluster URL)" -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- else if not .Values.secrets.callerTokenSecretName -}}
{{- fail "secrets.callerTokenSecretName is required for HTTP MCP when authMode is shared-bearer (in-cluster bind is non-loopback)" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "noderings-mcp.allowedHostsJSON" -}}
{{- $set := dict -}}
{{- range (.Values.config.http.allowedHosts | default list) -}}
{{- $_ := set $set . "1" -}}
{{- end -}}
{{- $name := include "noderings-mcp.fullname" . -}}
{{- $ns := .Release.Namespace | default "default" -}}
{{- $port := .Values.mcp.port | toString -}}
{{- range (list
  $name
  (printf "%s:%s" $name $port)
  (printf "%s.%s" $name $ns)
  (printf "%s.%s:%s" $name $ns $port)
  (printf "%s.%s.svc" $name $ns)
  (printf "%s.%s.svc:%s" $name $ns $port)
  (printf "%s.%s.svc.cluster.local" $name $ns)
  (printf "%s.%s.svc.cluster.local:%s" $name $ns $port)
) }}
{{- $_ := set $set . "1" -}}
{{- end -}}
{{- if .Values.ingress.enabled -}}
{{- range .Values.ingress.hosts -}}
{{- if .host -}}
{{- $_ := set $set .host "1" -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- keys $set | sortAlpha | toJson -}}
{{- end -}}

{{- define "noderings-mcp.multiReplica" -}}
{{- $multi := gt (int .Values.replicaCount) 1 -}}
{{- if and .Values.autoscaling.enabled (gt (int .Values.autoscaling.maxReplicas) 1) -}}
{{- $multi = true -}}
{{- end -}}
{{- if $multi -}}true{{- end -}}
{{- end -}}

{{- define "noderings-mcp.requireOrganizationID" -}}
{{- if ne (include "noderings-mcp.authMode" .) "oauth" -}}
{{- $id := .Values.config.backend.organizationID | toString -}}
{{- if not $id -}}
{{- fail "config.backend.organizationID is required when authMode is shared-bearer (pin the service-account tenant; do not take org from tool arguments)" -}}
{{- end -}}
{{- if not (regexMatch "(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$" $id) -}}
{{- fail "config.backend.organizationID must be a UUID" -}}
{{- end -}}
{{- else -}}
{{- $id := .Values.config.backend.organizationID | toString -}}
{{- if and $id (not (regexMatch "(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$" $id)) -}}
{{- fail "config.backend.organizationID must be a UUID when set" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "noderings-mcp.requireSessionAffinity" -}}
{{- if and (include "noderings-mcp.multiReplica" .) (not .Values.sessionAffinity.enabled) -}}
{{- fail "SessionBinder and mcp-go keep sessions in-process: replicaCount>1 or autoscaling.maxReplicas>1 requires sessionAffinity.enabled" -}}
{{- end -}}
{{- end -}}

{{- define "noderings-mcp.matchLabelsMapSet" -}}
{{- if and . (kindIs "map" .) (gt (len .) 0) -}}true{{- end -}}
{{- end -}}

{{- define "noderings-mcp.peerHasMatchLabels" -}}
{{- $ok := false -}}
{{- with .namespaceSelector }}
{{- if and .matchLabels (gt (len .matchLabels) 0) }}{{- $ok = true -}}{{- end }}
{{- end }}
{{- with .podSelector }}
{{- if and .matchLabels (gt (len .matchLabels) 0) }}{{- $ok = true -}}{{- end }}
{{- end }}
{{- if $ok -}}true{{- end -}}
{{- end -}}

{{- define "noderings-mcp.requireTLSSecure" -}}
{{- if .Values.config.backend.tlsInsecure -}}
{{- fail "config.backend.tlsInsecure is not allowed in-cluster (HTTP bind is non-loopback)" -}}
{{- end -}}
{{- end -}}

{{- define "noderings-mcp.requireEgressBackend" -}}
{{- if and .Values.networkPolicy.enabled .Values.networkPolicy.egressBackend.enabled -}}
{{- $ns := .Values.networkPolicy.egressBackend.namespaceSelector | default dict -}}
{{- $pod := .Values.networkPolicy.egressBackend.podSelector | default dict -}}
{{- if and (not (include "noderings-mcp.matchLabelsMapSet" $ns)) (not (include "noderings-mcp.matchLabelsMapSet" $pod)) -}}
{{- fail "networkPolicy.egressBackend requires namespaceSelector and/or podSelector matchLabels (do not allow TCP/10000 to any destination)" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "noderings-mcp.requireIngressFrom" -}}
{{- if .Values.networkPolicy.enabled -}}
{{- if not .Values.networkPolicy.ingressFrom -}}
{{- fail "networkPolicy.ingressFrom is required (do not leave MCP open to the namespace)" -}}
{{- end -}}
{{- range .Values.networkPolicy.ingressFrom -}}
{{- if not (include "noderings-mcp.peerHasMatchLabels" .) -}}
{{- fail "networkPolicy.ingressFrom peers must set namespaceSelector.matchLabels and/or podSelector.matchLabels" -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "noderings-mcp.requireMetricsScrape" -}}
{{- if and .Values.networkPolicy.enabled .Values.metrics.enabled -}}
{{- if not .Values.networkPolicy.metricsScrapeFrom -}}
{{- fail "networkPolicy.metricsScrapeFrom is required when metrics.enabled (do not leave :8082 open to the namespace)" -}}
{{- end -}}
{{- range .Values.networkPolicy.metricsScrapeFrom -}}
{{- if not (include "noderings-mcp.peerHasMatchLabels" .) -}}
{{- fail "networkPolicy.metricsScrapeFrom peers must set namespaceSelector.matchLabels and/or podSelector.matchLabels" -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "noderings-mcp.pdb" -}}
{{- $pdb := ge (int .Values.replicaCount) 2 -}}
{{- if and .Values.autoscaling.enabled (ge (int .Values.autoscaling.maxReplicas) 2) -}}
{{- $pdb = true -}}
{{- end -}}
{{- if $pdb -}}true{{- end -}}
{{- end -}}
