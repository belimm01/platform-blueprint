# ServiceClaim contract reference

A `ServiceClaim` is the small, stable platform API an application team fills in to request a paved-road deployment. `platformctl` loads the claim as a single JSON document, applies defaults, validates the whole contract, and renders deterministic GitOps configuration. This page is the field-by-field reference for that contract and the manifests it produces.

## Document rules

- The claim is a single JSON object. A file containing more than one top-level document is rejected.
- Unknown fields are rejected, so a typo such as `replica` fails loudly instead of being silently ignored.
- Defaults are applied before validation; an explicit value always overrides its default.
- A claim that fails validation produces no output and no external mutation.

## Fields

| Field | Type | Required | Default | Constraint |
| --- | --- | --- | --- | --- |
| `name` | string | yes | — | DNS label `^[a-z]([-a-z0-9]*[a-z0-9])?$`, at most 40 characters |
| `owner` | string | yes | — | DNS label `^[a-z]([-a-z0-9]*[a-z0-9])?$`, at most 40 characters |
| `repository` | string | yes | — | `https://github.com/<owner>/<repository>` URL with exactly two path segments, no credentials, query, fragment, or control characters |
| `image` | string | yes | — | Non-empty container reference without whitespace that includes an immutable tag, such as `ghcr.io/example/service:1.2.3` |
| `port` | integer | yes | — | Between 1 and 65535 |
| `environment` | string | no | `development` | One of `development`, `staging`, `production` |
| `replicas` | integer | no | `1` | Between 1 and 20; an explicit `0` is rejected rather than defaulted |
| `cpu` | string | no | `100m` | Positive CPU quantity `^(?:[1-9][0-9]*\|[1-9][0-9]*m\|0\.[0-9]*[1-9][0-9]*)$`, such as `250m`, `1`, or `0.5` |
| `memory` | string | no | `128Mi` | Positive binary quantity `^[1-9][0-9]*(?:Ki\|Mi\|Gi\|Ti)$`, such as `128Mi` or `2Gi` |
| `public` | boolean | no | `false` | Whether the service is reachable from outside the cluster |
| `labels` | object (string → string) | no | none | See [Labels](#labels) |

### Labels

Each label key and value is checked against the Kubernetes label grammar before any output is produced.

- A key is an optional prefix followed by a name. When a prefix is present, it is a DNS subdomain of at most 253 characters (`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`) separated from the name by a single `/`.
- A name is at most 63 characters matching `^[a-z0-9A-Z]([a-z0-9A-Z._-]*[a-z0-9A-Z])?$`.
- A value is empty or at most 63 characters of the same name grammar.
- The `platform.belimm.dev/` prefix is reserved for platform-owned metadata, so a claim that requests a key under it is rejected.

Validated labels are propagated to the provisioned namespace in sorted key order.

## Example

```json
{
  "name": "catalog-api",
  "owner": "commerce",
  "repository": "https://github.com/example/catalog-service",
  "image": "ghcr.io/example/catalog-service:1.2.3",
  "port": 8080,
  "environment": "production",
  "replicas": 3,
  "cpu": "250m",
  "memory": "256Mi",
  "public": false,
  "labels": {
    "cost-center": "commerce",
    "tier": "backend"
  }
}
```

```bash
go run ./cmd/platformctl validate -file examples/catalog-service.json
go run ./cmd/platformctl render -file examples/catalog-service.json
```

## Rendered output

`render` emits four documents. The same claim always renders byte-identical output.

1. A `Namespace` named `<owner>-<environment>` carrying `platform.belimm.dev/owner`, `platform.belimm.dev/environment`, and every validated claim label.
2. A fixed `ResourceQuota` named `workload-budget`. It is a namespace-wide budget shared across the owner's services, not derived from an individual claim.
3. A baseline `default-deny-ingress` `NetworkPolicy` that selects every pod in the namespace.
4. An Argo CD `Application` named from the owner, name, and environment, reduced to a hash-suffixed value within the 63-character Kubernetes name limit, that reconciles the team-owned chart.

### Field-to-output mapping

| Field | Rendered as |
| --- | --- |
| `name` | Argo CD `Application` name component |
| `owner` | Namespace prefix, `platform.belimm.dev/owner` label, `Application` name component |
| `environment` | Namespace suffix, `platform.belimm.dev/environment` label, `Application` name component |
| `repository` | `Application` `source.repoURL` |
| `image` | `image.repository` and `image.tag` Helm parameters |
| `port` | `service.port` Helm parameter |
| `replicas` | `replicaCount` Helm parameter |
| `public` | `ingress.enabled` Helm parameter (`"true"` or `"false"`) |
| `cpu` | `resources.requests.cpu` Helm parameter |
| `memory` | `resources.requests.memory` Helm parameter |
| `labels` | Namespace `metadata.labels`, in sorted key order |

## Boundaries

The rendered `Application` is a deployment boundary, not a full workload specification. The team-owned chart at `targetRevision: main`, `path: deploy/chart` consumes the emitted Helm parameters and supplies resource limits, health probes, and the concrete ingress rules, hosts, TLS, and network-policy allowances behind the `public` toggle. The platform conveys requested CPU and memory as requests and the exposure intent as `ingress.enabled`; it does not set limits or probes.

The contract requires an immutable image tag but does not verify registry immutability or emit a dedicated digest parameter. Require registry-enforced immutable tags for this contract, as described in [promotion and rollback](promotion-and-rollback.md).
