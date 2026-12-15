# Product Envelope

LiteAIG is a **self-hosted AI/Agent governance plane**. It governs identity,
routing, budgets, guardrails, audit/evidence, approvals, and configuration
lifecycle for model, MCP, and A2A traffic. It is not a general API gateway, an
agent runtime, or a public multi-tenant SaaS.

## Non-goals

- General L7 ingress, TLS termination, or WAF. Deploy LiteAIG behind Kong,
  Higress, Envoy, Nginx, or a cloud load balancer.
- A provider-count race. Native connectors cover OpenAI, Anthropic, Azure,
  Bedrock, Vertex, and Gemini; the long tail uses OpenAI-compatible endpoints or
  the LiteLLM bridge.
- An agent runtime, RAG platform, or workflow product.

## Profiles

`--profile` selects the product capability envelope without forking the binary
or the architecture. `--mode` remains the process topology (`all`, `gateway`,
`control`); profile and mode are orthogonal except that split mode requires
Standard or Enterprise.

| Capability | Lite (default) | Standard | Enterprise |
|---|---|---|---|
| Single binary / SQLite / single process | yes | yes | yes |
| Auth, virtual keys, tenant/project scope | yes | yes | yes |
| Routing, retries, failover, caches | yes | yes | yes |
| Budgets, quotas, RPM/TPM | yes | yes | yes |
| Input/output/streaming guardrails | yes | yes | yes |
| Audit, basic evidence, config lifecycle | yes | yes | yes |
| MCP / A2A / human approval | yes | yes | yes |
| PostgreSQL / RLS / tenant pools | — | yes | yes |
| Redis/Valkey coordination | — | yes | yes |
| Split gateway/control + signed bundles | — | yes | yes |
| Dynamic catalog feed | — | yes | yes |
| OTLP / analytics observability sinks | — | yes | yes |
| OIDC SSO | — | — | add-on |
| Federation | — | — | add-on |
| Evidence export archive (advanced evidence) | — | — | add-on |
| Multi-region DR / advanced retention | — | — | add-on |
| External Layer 3 shadow guard | — | — | add-on |
| Canary feedback / dashboard pack | — | — | add-on / deferred |
| General Ingress / WAF | — | — | never |

Lite still includes the minimal governance invariants; profile gating is a
product packaging boundary, not a security boundary. Authentication, policy,
budget, audit, and tenant scoping remain enforced in every profile.

## Default and migration

- The CLI default is `--profile=lite`.
- `--profile=standard` is required for PostgreSQL, Redis coordination, split
  mode, dynamic catalog, and OTLP/analytics sinks.
- `--profile=enterprise` is required for OIDC SSO and the external Layer 3
  shadow guard; other Enterprise capabilities are add-on surfaces.
- Using a capability outside the active profile fails startup with an explicit
  message; it is never silently ignored.
- Admin routes for capabilities outside the profile return
  `403 CAPABILITY_REQUIRED`; federation admin/data-plane paths and
  evidence-export (`advanced_evidence`) are disabled below Enterprise.
- Federation config validation rejects `federated_agents` and
  `federation_relationships` below Enterprise at publish/reconcile time.
- Evidence archive code lives in `internal/observability/evidence`; DR runtime
  tooling (`internal/platform/dr`, `cmd/drdrill`) is a separate add-on command
  and is blocked from core imports by architecture rules.
- `drdrill` requires `--profile=enterprise` (defaulting to enterprise for the
  add-on binary, rejecting lite/standard explicitly).
- `--mode=gateway` and `--mode=control` require `--profile=standard` or
  `--profile=enterprise`.

## Profile and add-on packaging

Profile is a runtime gear in the same binary. Add-on is an optional deployment
or configuration pack. Prefer the same binary plus profile gates; only split a
component into a separate chart/process when it has an independent lifecycle or
external dependency.

- Lite: one binary or `docker run` with SQLite
  (`deploy/helm/liteaig/examples/lite-values.yaml`).
- Standard: Helm values with PostgreSQL/Redis and split-plane secrets
  (`examples/split-plane-values.yaml`).
- Enterprise: the same chart with `profile: enterprise` plus add-on values
  (`examples/enterprise-values.yaml`) for SSO, federation, DR, and compliance
  export.

## Admission and complexity budget

Every new capability must answer: which pipeline stage it attaches to, which
existing interface it uses, its minimum profile, its default-off behavior, and
its test/owner/removal criteria. The repository's complexity budget
(`architecture/budget.yaml`) caps option fields, CLI flags, top-level modules,
migrations, direct dependencies, and package count.
