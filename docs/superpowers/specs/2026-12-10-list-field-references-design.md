# List-valued field references (#232)

## Intent

A `DependencyRule` can only protect a target that a dependent names in a
single string field, such as `.spec.vpcRef.name`. Real APIs often reference
several targets from one list, e.g. a VirtualMachine with
`spec.subnetRefs: [{name: a}, {name: b}]`. Deleting subnet `a` must be denied
while any VM lists it.

## Goals

- Rule authors can write a path that steps into a list:
  - list of objects: `.spec.subnetRefs[*].name`
  - plain list of names: `.spec.subnetNames[*]`
  - nested lists: `.spec.nics[*].subnetRefs[*].name`
- A dependent blocks deletion if **any** value at the path equals the target
  name.
- Existing rules keep working unchanged. The pattern is only extended, so this
  is not a breaking change.

## Non-goals

- Numeric indexes (`[0]`), filters (`[?(@.x)]`), map-key selectors, and the
  bare `[]` form.
- Fixing paths that step through a list without `[*]`, e.g.
  `.spec.subnetRefs.name`. They still resolve to nothing, as today. Flagging
  them is a separate follow-up.
- Checking a path against the dependent's schema when the rule is created.

## Anti-goals

- No new module dependency for path parsing (crossplane-runtime, JSONPath
  libraries).
- No increase in cyclomatic complexity:
  - every new function in `fieldpath` stays at 4 or less (today's `Resolve`
    is 7);
  - `listDependents` stays at 7, because the `if` stays an `if`.
  - Both baselines were measured with golangci-lint's gocyclo linter on
    2026-12-10.

## Approaches

| | Syntax | Trade-off |
|---|---|---|
| **A. `[*]` (picked)** | `.spec.subnetRefs[*].name` | Explicit and the same as kubectl JSONPath, RFC 9535 and crossplane-runtime `fieldpath`. Needs a pattern change. |
| B. `[]` | `.spec.subnetRefs[].name` | Same as A, but the less familiar JMESPath / kustomize-hint form. |
| C. Lists walked automatically | `.spec.subnetRefs.name` | No API change, as in kustomize nameReference. But the rule no longer shows that a list is involved, and paths are written by rule authors, not by people who know the schema. |

A was picked: it matches the syntax users already know from kubectl, and the
list stays visible in the rule. It is built in-repo, without new modules.

## Design

**API (`api/v1alpha1/types.go`, `FieldReference.Path`)**

- The pattern lets every segment carry an optional `[*]` suffix:
  `^\.?[a-zA-Z_][a-zA-Z0-9_]*(\[\*\])?(\.[a-zA-Z_][a-zA-Z0-9_]*(\[\*\])?)+$`
- At least two segments are still required. MinLength and MaxLength stay
  unchanged.
- The doc comment changes from "array indexing and wildcards are not
  supported" to describe `[*]` with examples.
- Regenerate the files with `make manifests`: CRD, kcp APIResourceSchema, and
  their chart copies. The APIResourceSchema gets a new `vYYMMDD-<hash>` name,
  and the APIExport is updated to point at it.

**Resolver (`internal/fieldpath`)**

- `Resolve(obj map[string]any, path string) []string` replaces the
  single-string version. It has one caller.
- The path is parsed into segments `{key string, each bool}`.
- The tree is walked by small functions, each with complexity 4 or less:
  - `parse` splits the path into segments.
  - `walk` handles a map lookup and either recurses or hands off to
    `walkEach`.
  - `walkEach` loops over list items.
  - `leaf` keeps only string values.
- Missing keys, wrong types and non-string leaves are dropped silently, as
  today. Empty strings are dropped too: a target name is never empty.
- Recursion depth is bounded by the number of segments, which MaxLength 253
  caps.

**Webhook (`internal/webhook/deletion_validator.go`, `listDependents`)**

- `val == targetName` becomes
  `slices.Contains(fieldpath.Resolve(...), targetName)`.
- Blocker IDs, deduplication and the denial message stay unchanged. One
  dependent is listed once, however many of its entries match.

**Docs**

- `docs/architecture.md`: the "Field Path Resolution" section.
- `docs/getting-started.md`: add a list example.
- `README.md`: the field path mentions.

## Testing

- `fieldpath` table tests:
  - existing scalar paths are unchanged;
  - a list of objects, a plain list and nested lists;
  - an empty list, mixed element types, a missing key, and `[*]` on a
    non-list.
- `FuzzResolve` keeps running against the new signature.
- `deletion_validator_test.go`: a `listDependents` case with a list path, where
  one dependent matches through its second element.
- e2e and integration tests should model the real case, so they use subnets
  rather than a made-up field:
  - Add a `subnets` resource to the `network.test.io` test provider: a new
    APIResourceSchema, plus an entry in the APIExport.
  - Add `spec.subnetRefs: [{name}]` to the VirtualMachine schema.
  - Add a second dependency to `vm-dependencies` for `subnets`, at
    `.spec.subnetRefs[*].name`.
  - `my-vm` references two subnets.
  - Check that deleting the subnet in the second list position is denied.
  - Check that deleting a subnet no VM lists is allowed.
  - Plain string lists and nested lists are covered by unit tests only.
- Complexity check: the `gocyclo` linter in golangci-lint with
  `min-complexity: 5` on `internal/fieldpath`, run one-off from a scratch
  config, so the repo's lint config stays unchanged. Use
  `bin/go/golangci-lint`. The older `bin/golangci-lint` is a stale leftover
  built with Go 1.26.
- `make test`, `make lint`, `make manifests` with a clean diff afterwards, and
  `helm lint`.

## Left to the builder

- Exact function names and the error-free signature of `parse`, as long as
  the complexity bound holds.
- Fixture file names for the subnet schema and objects.

Decision record: `architecture/ADR-002-list-field-references.md`.
