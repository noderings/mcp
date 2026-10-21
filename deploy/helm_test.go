package deploy_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func chartDir(t *testing.T) string {
	t.Helper()
	return filepath.Join("helm", "noderings-mcp")
}

func promotedChartDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "helm-charts", "apps", "noderings-mcp")
	if _, err := os.Stat(filepath.Join(dir, "Chart.yaml")); err != nil {
		t.Skip("promoted chart not present (helm-charts/apps/noderings-mcp)")
	}
	return dir
}

func requireHelm(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm not installed")
	}
}

const helmTestOrgID = "11111111-1111-4111-8111-111111111111"

func helmCISets() []string {
	return []string{
		"--set", "config.backend.organizationID=" + helmTestOrgID,
		"--set", "secrets.backendTokenSecretName=noderings-mcp-sa-token",
		"--set", "secrets.callerTokenSecretName=noderings-mcp-caller-token",
	}
}

func helmEgressSets() []string {
	return []string{
		"--set", "networkPolicy.egressBackend.namespaceSelector.kubernetes\\.io/metadata\\.name=api",
	}
}

func helmMetricsScrapeSets() []string {
	return []string{
		"--set", "networkPolicy.metricsScrapeFrom[0].namespaceSelector.matchLabels.kubernetes\\.io/metadata\\.name=monitoring",
		"--set", "networkPolicy.metricsScrapeFrom[0].podSelector.matchLabels.app\\.kubernetes\\.io/name=prometheus",
	}
}

func helmNetworkPolicySets() []string {
	args := append([]string{}, helmIngressIsolation()...)
	args = append(args, helmEgressSets()...)
	args = append(args, helmMetricsScrapeSets()...)
	return args
}

func helmTemplate(t *testing.T, extra ...string) (string, error) {
	t.Helper()
	args := append(helmCISets(), helmNetworkPolicySets()...)
	args = append(args, extra...)
	return helmTemplateChart(t, chartDir(t), args...)
}

func helmTemplateChart(t *testing.T, dir string, extra ...string) (string, error) {
	t.Helper()
	requireHelm(t)
	args := append([]string{"template", "noderings-mcp", dir}, extra...)
	cmd := exec.Command("helm", args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestHelmTemplateRequiresOrganizationID(t *testing.T) {
	out, err := helmTemplateChart(t, chartDir(t))
	require.Error(t, err, out)
	require.Contains(t, out, "organizationID")
}

func TestHelmTemplateRequiresBackendTokenSecret(t *testing.T) {
	out, err := helmTemplateChart(t, chartDir(t),
		"--set", "config.backend.organizationID="+helmTestOrgID,
		"--set", "secrets.callerTokenSecretName=noderings-mcp-caller-token",
	)
	require.Error(t, err, out)
	require.Contains(t, out, "backendTokenSecretName")
}

func TestHelmTemplateRequiresCallerTokenSecret(t *testing.T) {
	out, err := helmTemplateChart(t, chartDir(t),
		"--set", "config.backend.organizationID="+helmTestOrgID,
		"--set", "secrets.backendTokenSecretName=noderings-mcp-sa-token",
	)
	require.Error(t, err, out)
	require.Contains(t, out, "callerTokenSecretName")
}

func TestHelmTemplateRejectsNonUUIDOrganizationID(t *testing.T) {
	out, err := helmTemplateChart(t, chartDir(t), "--set", "config.backend.organizationID=not-a-uuid")
	require.Error(t, err, out)
	require.Contains(t, out, "UUID")
}

func TestHelmTemplateRejectsTLSInsecure(t *testing.T) {
	out, err := helmTemplate(t, "--set", "config.backend.tlsInsecure=true")
	require.Error(t, err, out)
	require.Contains(t, out, "tlsInsecure")
}

func helmOAuthSets() []string {
	return []string{
		"--set", "config.http.authMode=oauth",
		"--set", "secrets.callerTokenSecretName=",
		"--set", "config.backend.organizationID=",
		"--set", "config.http.oauth.issuer=https://api.example.com",
		"--set", "config.http.oauth.resource=https://mcp.example.com/mcp",
		"--set", "config.http.oauth.jwksURL=https://api.example.com/.well-known/jwks.json",
	}
}

func TestHelmTemplateRejectsJWKSInsecureSkipVerify(t *testing.T) {
	args := append(helmCISets(), helmNetworkPolicySets()...)
	args = append(args, helmOAuthSets()...)
	args = append(args, "--set", "config.http.oauth.jwksInsecureSkipVerify=true")
	out, err := helmTemplateChart(t, chartDir(t), args...)
	require.Error(t, err, out)
	require.Contains(t, out, "jwksInsecureSkipVerify")
}

func TestHelmTemplateRequiresEgressBackendSelector(t *testing.T) {
	out, err := helmTemplateChart(t, chartDir(t), append(append(helmCISets(), helmIngressIsolation()...), helmMetricsScrapeSets()...)...)
	require.Error(t, err, out)
	require.Contains(t, out, "egressBackend")
}

func TestHelmTemplateRequiresMetricsScrapeFrom(t *testing.T) {
	out, err := helmTemplateChart(t, chartDir(t), append(append(helmCISets(), helmIngressIsolation()...), helmEgressSets()...)...)
	require.Error(t, err, out)
	require.Contains(t, out, "metricsScrapeFrom")
}

func TestHelmTemplateRequiresIngressFrom(t *testing.T) {
	out, err := helmTemplateChart(t, chartDir(t), append(append(helmCISets(), helmEgressSets()...), helmMetricsScrapeSets()...)...)
	require.Error(t, err, out)
	require.Contains(t, out, "ingressFrom")
}

func TestHelmTemplateDefaultOmitsIngressAndPDB(t *testing.T) {
	out, err := helmTemplate(t)
	require.NoError(t, err, out)
	require.Contains(t, out, helmTestOrgID)
	require.Contains(t, out, "kind: Deployment")
	require.Contains(t, out, "topologySpreadConstraints:")
	require.Contains(t, out, "kubernetes.io/hostname")
	require.Contains(t, out, "runAsUser: 1000")
	require.Contains(t, out, "kind: NetworkPolicy")
	require.Contains(t, out, "kubernetes.io/metadata.name: api")
	require.Contains(t, out, "app.kubernetes.io/name: prometheus")
	require.Contains(t, out, "port: 8082")
	require.Contains(t, out, "name: ingress")
	require.NotContains(t, out, "podSelector: {}")
	require.Contains(t, out, "noderings-mcp.default.svc.cluster.local")
	require.Contains(t, out, "noderings-mcp-sa-token")
	require.Contains(t, out, "noderings-mcp-caller-token")
	require.Contains(t, out, "TOKEN_FILE")
	require.Contains(t, out, "defaultMode: 288")
	require.NotContains(t, out, "- provider")
	require.Contains(t, out, "maxUnavailable: 0")
	require.Contains(t, out, "automountServiceAccountToken: false")
	require.Contains(t, out, "path: /readyz")
	require.Contains(t, out, "mountPath: /tmp")
	require.NotContains(t, out, "kind: Ingress")
	require.NotContains(t, out, "kind: PodDisruptionBudget")
	require.NotContains(t, out, "kind: HorizontalPodAutoscaler")
	require.NotContains(t, out, "sessionAffinity: ClientIP")
	require.NotContains(t, out, "Bearer")
	require.NotContains(t, out, "targetPort: healthz")
	require.NotContains(t, out, "targetPort: metrics")
}

func TestHelmTemplateReplicasTwoRequiresSessionAffinity(t *testing.T) {
	out, err := helmTemplate(t, "--set", "replicaCount=2")
	require.Error(t, err, out)
	require.Contains(t, out, "sessionAffinity.enabled")
}

func TestHelmTemplateAutoscalingRequiresSessionAffinity(t *testing.T) {
	out, err := helmTemplate(t, "--set", "autoscaling.enabled=true")
	require.Error(t, err, out)
	require.Contains(t, out, "sessionAffinity.enabled")
}

func TestHelmTemplatePDBWhenReplicasAtLeastTwo(t *testing.T) {
	out, err := helmTemplate(t, "--set", "replicaCount=2", "--set", "sessionAffinity.enabled=true")
	require.NoError(t, err, out)
	require.Contains(t, out, "kind: PodDisruptionBudget")
	require.Contains(t, out, "minAvailable: 1")
	require.Contains(t, out, "unhealthyPodEvictionPolicy: IfHealthyBudget")
	require.NotContains(t, out, "AlwaysAllow")
	require.Contains(t, out, "sessionAffinity: ClientIP")
	require.Contains(t, out, "timeoutSeconds: 1800")
	require.NotContains(t, out, "kind: Ingress")
	require.NotContains(t, out, "kind: HorizontalPodAutoscaler")
}

func TestHelmTemplateHPAWithSessionAffinity(t *testing.T) {
	out, err := helmTemplate(t,
		"--set", "autoscaling.enabled=true",
		"--set", "autoscaling.minReplicas=1",
		"--set", "autoscaling.maxReplicas=3",
		"--set", "sessionAffinity.enabled=true",
	)
	require.NoError(t, err, out)
	require.Contains(t, out, "kind: HorizontalPodAutoscaler")
	require.Contains(t, out, "minReplicas: 1")
	require.Contains(t, out, "maxReplicas: 3")
	require.Contains(t, out, "targetCPUUtilizationPercentage: 80")
	require.Contains(t, out, "kind: PodDisruptionBudget")
	require.Contains(t, out, "sessionAffinity: ClientIP")
	require.NotContains(t, out, "\n  replicas:")
}

func helmIngressIsolation() []string {
	return []string{
		"--set", "networkPolicy.ingressFrom[0].namespaceSelector.matchLabels.name=ingress",
	}
}

func TestHelmTemplateIngressRequiresCallerAuth(t *testing.T) {
	out, err := helmTemplateChart(t, chartDir(t),
		"--set", "config.backend.organizationID="+helmTestOrgID,
		"--set", "secrets.backendTokenSecretName=noderings-mcp-sa-token",
		"--set", "ingress.enabled=true",
	)
	require.Error(t, err, out)
	require.Contains(t, out, "callerTokenSecretName")
}

func TestHelmTemplateIngressRequiresTLS(t *testing.T) {
	out, err := helmTemplate(t, append([]string{
		"--set", "ingress.enabled=true",
		"--set", "secrets.callerTokenSecretName=noderings-mcp-caller-token",
		"--set", "ingress.hosts[0].host=mcp.example.com",
	}, helmIngressIsolation()...)...)
	require.Error(t, err, out)
	require.Contains(t, out, "ingress.tls")
}

func TestHelmTemplateIngressRequiresIngressFrom(t *testing.T) {
	out, err := helmTemplateChart(t, chartDir(t), append(append(helmCISets(), helmEgressSets()...), append(helmMetricsScrapeSets(),
		"--set", "ingress.enabled=true",
		"--set", "secrets.callerTokenSecretName=noderings-mcp-caller-token",
		"--set", "ingress.hosts[0].host=mcp.example.com",
		"--set", "ingress.tls[0].hosts[0]=mcp.example.com",
		"--set", "ingress.tls[0].secretName=noderings-mcp-tls",
	)...)...)
	require.Error(t, err, out)
	require.Contains(t, out, "ingressFrom")
}

func TestHelmTemplateRejectsEmptyIngressFromPeer(t *testing.T) {
	out, err := helmTemplateChart(t, chartDir(t), append(append(helmCISets(), helmEgressSets()...), append(helmMetricsScrapeSets(),
		"--set-json", `networkPolicy.ingressFrom=[{"podSelector":{}}]`,
	)...)...)
	require.Error(t, err, out)
	require.Contains(t, out, "ingressFrom")
}

func TestHelmTemplateIngressRequiresNetworkPolicy(t *testing.T) {
	out, err := helmTemplate(t, append([]string{
		"--set", "ingress.enabled=true",
		"--set", "networkPolicy.enabled=false",
		"--set", "secrets.callerTokenSecretName=noderings-mcp-caller-token",
		"--set", "ingress.hosts[0].host=mcp.example.com",
		"--set", "ingress.tls[0].hosts[0]=mcp.example.com",
		"--set", "ingress.tls[0].secretName=noderings-mcp-tls",
	}, helmIngressIsolation()...)...)
	require.Error(t, err, out)
	require.Contains(t, out, "networkPolicy.enabled")
}

func TestHelmTemplateIngressWithTLSAndCallerAuth(t *testing.T) {
	out, err := helmTemplate(t, append([]string{
		"--set", "ingress.enabled=true",
		"--set", "secrets.callerTokenSecretName=noderings-mcp-caller-token",
		"--set", "ingress.ingressClassName=traefik-public",
		"--set", "ingress.hosts[0].host=mcp.example.com",
		"--set", "ingress.hosts[0].paths[0].path=/mcp",
		"--set", "ingress.hosts[0].paths[0].pathType=Prefix",
		"--set", "ingress.tls[0].hosts[0]=mcp.example.com",
		"--set", "ingress.tls[0].secretName=noderings-mcp-tls",
	}, helmIngressIsolation()...)...)
	require.NoError(t, err, out)
	require.Contains(t, out, "kind: Ingress")
	require.Contains(t, out, "ingressClassName: traefik-public")
	require.Contains(t, out, "mcp.example.com")
	require.Contains(t, out, "secretName: noderings-mcp-tls")
	require.Contains(t, out, "noderings-mcp-caller-token")
	require.Contains(t, out, "noderings-mcp.default.svc.cluster.local")
	require.NotContains(t, out, "kind: PodDisruptionBudget")
}

func TestHelmTemplateIngressStickyWhenAffinityEnabled(t *testing.T) {
	out, err := helmTemplate(t, append([]string{
		"--set", "ingress.enabled=true",
		"--set", "secrets.callerTokenSecretName=noderings-mcp-caller-token",
		"--set", "ingress.ingressClassName=traefik-public",
		"--set", "ingress.hosts[0].host=mcp.example.com",
		"--set", "ingress.hosts[0].paths[0].path=/mcp",
		"--set", "ingress.hosts[0].paths[0].pathType=Prefix",
		"--set", "ingress.tls[0].hosts[0]=mcp.example.com",
		"--set", "ingress.tls[0].secretName=noderings-mcp-tls",
		"--set", "replicaCount=2",
		"--set", "sessionAffinity.enabled=true",
	}, helmIngressIsolation()...)...)
	require.NoError(t, err, out)
	require.Contains(t, out, "kind: Ingress")
	require.Contains(t, out, "service.sticky.cookie")
	require.Contains(t, out, "mcp-affinity")
	require.Contains(t, out, "sessionAffinity: ClientIP")
	require.Contains(t, out, "kind: PodDisruptionBudget")
}

func TestPromotedHelmChartRendersAndPinsDigest(t *testing.T) {
	dir := promotedChartDir(t)

	out, err := helmTemplateChart(t, dir)
	require.Error(t, err, out)
	require.Contains(t, out, "organizationID")

	out, err = helmTemplateChart(t, dir, append(helmCISets(), helmNetworkPolicySets()...)...)
	require.NoError(t, err, out)
	require.Contains(t, out, "kind: Deployment")
	require.Contains(t, out, "ghcr.io/noderings/mcp:0.1.0")
	require.Contains(t, out, "noderings-mcp.default.svc.cluster.local")
	require.NotContains(t, out, "Bearer")

	prod := filepath.Join(dir, "values-production.yaml")
	out, err = helmTemplateChart(t, dir, append([]string{"-f", prod}, helmCISets()...)...)
	require.Error(t, err, out)
	require.Contains(t, out, "image.digest")

	digest := "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	out, err = helmTemplateChart(t, dir, append([]string{"-f", prod, "--set", "image.digest=" + digest}, helmCISets()...)...)
	require.NoError(t, err, out)
	require.Contains(t, out, "ghcr.io/noderings/mcp@"+digest)
	require.NotContains(t, out, "mcp-noderings:0.1.0")
	require.Contains(t, out, "registry-pull-secret")
	require.Contains(t, out, "api.example:10000")
	require.NotContains(t, out, "Bearer")
}
