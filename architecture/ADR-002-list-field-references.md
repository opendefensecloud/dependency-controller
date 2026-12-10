# ADR-002: List-valued field references use `[*]` and any-match

- **Status:** Accepted
- **Date:** 2026-12-10
- **Issue:** #232

## Context

`FieldReference.Path` only addresses a single string field, such as
`.spec.vpcRef.name`. Dependents often reference several targets from one list,
e.g. a VirtualMachine with `spec.subnetRefs: [{name: a}, {name: b}]`. Such
targets cannot be protected today. A path like `.spec.subnetRefs.name` passes
validation but resolves to nothing, so it protects nothing and gives no
warning.

Other APIs handle references inside lists in one of three ways:

- **An explicit wildcard in the path:**
  - kubectl JSONPath and RFC 9535 use `[*]`;
  - crossplane-runtime `fieldpath` uses `spec.containers[*].args[*]`;
  - JMESPath, used by Kyverno, uses `[*]` and `[]`;
  - Rego, used by Gatekeeper, uses `[_]`.
- **Implicit traversal:** kustomize's nameReference config
  (`spec/volumes/configMap/name`) steps into lists without marking them. Google
  AIP-160 allows this only through the `:` (has) operator.
- **No path syntax for lists:** CRD `selectableFields` (KEP-4358) allows
  scalar dot-paths only. Kubernetes' own in-use protection, such as the PVC
  protection controller, walks the lists in code.

Where lists are supported, the semantics agree: a reference matches if any
element matches. controller-runtime field indexes work the same way: the
extractor returns `[]string` and a lookup matches on any value.

## Decision

- **Syntax:** a path segment may end in `[*]` to step into every element of
  a list, e.g. `.spec.subnetRefs[*].name`, `.spec.subnetNames[*]` or
  `.spec.nics[*].subnetRefs[*].name`. Numeric indexes, filters, map-key
  selectors and the bare `[]` form are not supported.
- **Semantics:** a dependent blocks deletion of a target if any value at the
  path equals the target's name.
- **Implementation:** the parser and resolver are built in `internal/fieldpath`,
  with no new module dependency. Each function stays at cyclomatic
  complexity 4 or less.

Implicit traversal (kustomize style) was rejected:

- rule authors write paths without seeing the dependent's schema;
- a rule that silently covers a list is harder to review.

Reusing crossplane-runtime `fieldpath` was rejected because it pulls in a large
module for a few lines of parsing.

## Consequences

- Existing rules keep their meaning: the path pattern is only extended. This
  is not a breaking change within `v1alpha1`.
- The CRD and the kcp APIResourceSchema change. The APIResourceSchema gets a
  new name, and the APIExport moves to it on upgrade.
- A path that steps through a list without `[*]` still matches nothing.
  Detecting and reporting such paths is left to a follow-up.
- Adding indexes or filters later would extend the same bracket syntax without
  breaking `[*]`.
