package render

import (
	"strings"
	"testing"

	"github.com/belimm01/platform-blueprint/internal/claim"
)

func renderClaim(owner, name string) claim.ServiceClaim {
	return claim.ServiceClaim{Name: name, Owner: owner, Repository: "https://github.com/example/catalog", Image: "ghcr.io/example/catalog:1.2.3", Port: 8080, Environment: "production", Replicas: 3, CPU: "250m", Memory: "256Mi"}
}

func TestManifestsContainPlatformGuardrailsAndGitOpsApplication(t *testing.T) {
	data, err := Manifests(renderClaim("commerce", "catalog-api"))
	if err != nil {
		t.Fatal(err)
	}
	output := string(data)
	for _, want := range []string{"commerce-production", "name: commerce-catalog-api-productio-", "kind: ResourceQuota", "kind: NetworkPolicy", "kind: Application", "ghcr.io/example/catalog", "1.2.3"} {
		if !strings.Contains(output, want) {
			t.Errorf("rendered output does not contain %q", want)
		}
	}
}

func TestManifestsPropagateClaimLabelsToNamespaceInSortedOrder(t *testing.T) {
	c := renderClaim("commerce", "catalog-api")
	c.Labels = map[string]string{"tier": "backend", "cost-center": "commerce"}
	data, err := Manifests(c)
	if err != nil {
		t.Fatal(err)
	}
	output := string(data)
	namespace, _, found := strings.Cut(output, "\n---")
	if !found {
		t.Fatal("rendered output has no namespace document")
	}
	want := "  labels:\n" +
		"    platform.belimm.dev/owner: commerce\n" +
		"    platform.belimm.dev/environment: production\n" +
		"    cost-center: \"commerce\"\n" +
		"    tier: \"backend\""
	if !strings.Contains(namespace, want) {
		t.Fatalf("namespace labels block mismatch:\n%s", namespace)
	}
}

func TestManifestsOmitClaimLabelBlockWhenNoLabels(t *testing.T) {
	data, err := Manifests(renderClaim("commerce", "catalog-api"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "    platform.belimm.dev/environment: production\n---\n") {
		t.Fatalf("expected the namespace document to end directly after platform labels:\n%s", data)
	}
}

func TestManifestsEmitIngressToggleFromPublicFlag(t *testing.T) {
	public := renderClaim("commerce", "catalog-api")
	public.Public = true
	withIngress, err := Manifests(public)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(withIngress), "- name: ingress.enabled\n          value: \"true\"") {
		t.Fatalf("public claim did not enable the ingress parameter:\n%s", withIngress)
	}

	private, err := Manifests(renderClaim("commerce", "catalog-api"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(private), "- name: ingress.enabled\n          value: \"false\"") {
		t.Fatalf("non-public claim did not disable the ingress parameter:\n%s", private)
	}
}

func TestManifestsRequireTaggedImage(t *testing.T) {
	c := renderClaim("commerce", "catalog-api")
	c.Image = "ghcr.io/example/catalog"
	if _, err := Manifests(c); err == nil {
		t.Fatal("expected untagged image to be rejected")
	}
}

func TestApplicationNamesAreUniqueAcrossOwnersAndHyphenatedComponents(t *testing.T) {
	commerce, err := Manifests(renderClaim("commerce", "api"))
	if err != nil {
		t.Fatal(err)
	}
	identity, err := Manifests(renderClaim("identity", "api"))
	if err != nil {
		t.Fatal(err)
	}
	ambiguousA := resourceName("a-b", "c", "production")
	ambiguousB := resourceName("a", "b-c", "production")
	if string(commerce) == string(identity) || ambiguousA == ambiguousB {
		t.Fatal("distinct claim tuples produced a colliding application name")
	}
	if !strings.Contains(string(commerce), "name: commerce-api-production-") || !strings.Contains(string(identity), "name: identity-api-production-") {
		t.Fatal("application names do not retain a readable owner prefix")
	}
}

func TestResourceNameResistsKnownShortHashCollision(t *testing.T) {
	owner := strings.Repeat("o", 40)
	first := resourceName(owner, "serviceprefixx0001tb", "production")
	second := resourceName(owner, "serviceprefixx001ovv", "production")
	if first == second {
		t.Fatalf("known 32-bit collision produced identical resource name %q", first)
	}
}

func TestResourceNameIsStableAndDNSLengthSafe(t *testing.T) {
	name := resourceName(strings.Repeat("a", 40), strings.Repeat("b", 40), "development")
	if len(name) > 63 {
		t.Fatalf("resource name has %d characters", len(name))
	}
	if name != resourceName(strings.Repeat("a", 40), strings.Repeat("b", 40), "development") {
		t.Fatal("resource name is not deterministic")
	}
}
