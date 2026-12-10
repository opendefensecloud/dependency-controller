# List-valued Field References Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let `DependencyRule` field paths step into lists with `[*]`, so a
dependent blocks deletion when any list entry names the target.

**Architecture:**
- `internal/fieldpath` parses the path into segments and walks the object,
  returning every string value at the path.
- The webhook's `listDependents` checks whether the target name is among
  those values.
- The CRD path pattern gains an optional `[*]` per segment.
- Fixtures model a VirtualMachine's `spec.subnetRefs` pointing at Subnets.

**Tech Stack:** Go 1.27, controller-gen and apigen (`make manifests`), kcp,
Ginkgo integration and e2e suites, plain `testing` for unit tests (matching
the existing packages).

**Spec:** `docs/superpowers/specs/2026-12-10-list-field-references-design.md`.
**ADR:** `architecture/ADR-002-list-field-references.md`.

## Global Constraints

- No new module dependency. Use the standard library only (`strings`,
  `slices`).
- Cyclomatic complexity (gocyclo):
  - every new function in `internal/fieldpath` is at 4 or less;
  - `(*DeletionValidator).listDependents` stays at 7.
- Path syntax: an optional `[*]` suffix per segment. No numeric indexes, no
  bare `[]`, no filters.
- Semantics: any match. One dependent produces at most one blocker.
- Existing scalar paths must resolve exactly as before.
- Commits:
  - Never run `git commit`.
  - Stage the files, then give the user a
    `gitcs '<conventional commit message>'` command and wait.
  - No AI attribution anywhere.
- Branch: `feature/232/list-field-references`. Never work on `main`.
- Minimal diff: don't touch unrelated files. The stray
  `test/fixtures/dependencyrule-vm-dependencies copy.yaml` stays out of scope.

## Review Focus

1. **A list that names the target twice** (`[b, b]`) should produce one
   blocker for that dependent, not two. Pinned in Task 1,
   `TestListDependents_ListPath`.
2. **List elements of mixed types** should not panic: `nil`, numbers, plain
   strings inside an object list, objects with no `name`, and objects whose
   `name` is not a string are skipped. Pinned in Task 1, `TestResolve`
   "mixed elements".
3. **A path ending in `[*]` over a list of objects** (`.spec.subnetRefs[*]`)
   should match nothing, because leaves must be strings. Pinned in Task 1,
   `TestResolve`.
4. **The old-style path through a list** (`.spec.subnetRefs.name`, no `[*]`)
   still matches nothing, as the spec's non-goal says. This is pinned so the
   behaviour stays intentional. Pinned in Task 1, `TestResolve`.
5. **Malformed paths that reach the resolver without API validation**
   (`[*]`, `.a[*][*]`, `.a.[*]`, `..`) should return nil and never panic.
   Pinned in Task 1 by `FuzzResolve` seeds.

---

### Task 1: Resolver with `[*]` and any-match in the webhook

**Files:**
- Modify: `internal/fieldpath/fieldpath.go` (full rewrite of the file body)
- Modify: `internal/fieldpath/fieldpath_test.go`
- Modify: `internal/webhook/deletion_validator.go:188-189`
- Test: `internal/webhook/deletion_validator_test.go`

**Interfaces:**
- Produces: `func Resolve(obj map[string]any, path string) []string`. Its
  callers rely on it in Task 3, through the webhook.
- Internal to the package:
  - `type segment struct { key string; each bool }`
  - `func parse(path string) []segment`
  - `func walk(node any, segs []segment) []string`
  - `func walkEach(node any, segs []segment) []string`
  - `func leaf(node any) []string`

- [ ] **Step 1: Rewrite `TestResolve` for the new return type and add list cases**

  In `fieldpath_test.go`:
  - Change `want string` to `want []string` and compare with
    `slices.Equal`; `nil` means no match.
  - Keep every existing case, with `want: []string{"my-vpc"}` or `nil`.
  - Add these keys under `spec` in the test object:

  ```go
  "subnetRefs":  []any{map[string]any{"name": "a"}, map[string]any{"name": "b"}},
  "subnetNames": []any{"x", "y"},
  "nics": []any{
      map[string]any{"subnetRefs": []any{map[string]any{"name": "n1"}, map[string]any{"name": "n2"}}},
      map[string]any{"subnetRefs": []any{map[string]any{"name": "n3"}}},
  },
  "empty":     []any{},
  "mixed":     []any{map[string]any{"name": "ok"}, "str", nil, int64(1), map[string]any{"name": int64(2)}, map[string]any{"other": "x"}, map[string]any{"name": ""}},
  "emptyName": "",
  ```

  New cases (`name`, `path`, `want`):

  | name | path | want |
  |---|---|---|
  | list of objects | `.spec.subnetRefs[*].name` | `{"a","b"}` |
  | plain list | `.spec.subnetNames[*]` | `{"x","y"}` |
  | nested lists | `.spec.nics[*].subnetRefs[*].name` | `{"n1","n2","n3"}` |
  | empty list | `.spec.empty[*].name` | `nil` |
  | mixed elements | `.spec.mixed[*].name` | `{"ok"}` |
  | wildcard on non-list | `.spec.vpcRef[*].name` | `nil` |
  | list without wildcard | `.spec.subnetRefs.name` | `nil` |
  | wildcard ends on objects | `.spec.subnetRefs[*]` | `nil` |
  | empty string leaf | `.spec.emptyName` | `nil` |
  | double wildcard | `.spec.subnetNames[*][*]` | `nil` |
  | missing list | `.spec.nope[*].name` | `nil` |

  - In `TestResolve_NilObj`, assert `got == nil`.
  - In `FuzzResolve`:
    - add the seeds `".spec.subnetRefs[*].name"`, `".spec.list[*]"`,
      `"[*]"`, `".a[*][*]"`, `".a.[*]"` and `".spec.list[*].x[*]"`;
    - keep `"list": []any{"a", "b"}` in the fuzz object and add
      `"refs": []any{map[string]any{"name": "r"}}`.

- [ ] **Step 2: Run the tests and confirm they fail**

  Run: `go test ./internal/fieldpath/`

  Expected: a compile failure (mismatched types `string` and `[]string`).

- [ ] **Step 3: Implement the resolver in `internal/fieldpath/fieldpath.go`**

  - `parse`: trim the leading `.`, split on `.`, and for each part
    `key, each := strings.CutSuffix(part, "[*]")`.
  - `walk`:
    - with no segments left, return `leaf(node)`;
    - assert `node.(map[string]any)` and return nil if it isn't one;
    - look up `segs[0].key` with no `ok` check: a missing key gives nil and
      falls through;
    - if `each` is set, return `walkEach(value, segs[1:])`, otherwise
      `walk(value, segs[1:])`.
  - `walkEach`: assert `node.([]any)` and append `walk(item, segs)` for each
    item.
  - `leaf`: return `[]string{s}` only for a non-empty `string`, otherwise nil.
  - `Resolve`: return `walk(obj, parse(path))`.
  - Update the doc comment on `Resolve`:
    - it returns all string values at the path;
    - `[*]` steps into every list element;
    - missing fields, wrong types and empty strings give no value;
    - include the example `.spec.subnetRefs[*].name`.

- [ ] **Step 4: Run the fieldpath tests and confirm they pass**

  Run: `go test ./internal/fieldpath/ && go test -run=^$ -fuzz=FuzzResolve -fuzztime=30s ./internal/fieldpath/`

  Expected: `ok` both times, and no fuzz failures.

- [ ] **Step 5: Add `TestListDependents_ListPath` in `deletion_validator_test.go`**

  - Add a helper next to `vpcPeering`:

    ```go
    func vmWithSubnets(namespace, name string, subnets ...string) *unstructured.Unstructured
    ```

    It builds `compute.test.io/v1` `VirtualMachine`, with
    `spec.subnetRefs` as `[]any` of `map[string]any{"name": s}`.
  - Entry fields:
    - `DependentGVR` is `{compute.test.io v1 virtualmachines}`;
    - `DependentGVK` is `Kind: "VirtualMachine"`;
    - `MatchedField` is
      `IndexedField{FieldPath: ".spec.subnetRefs[*].name", TargetGVR: {network.test.io v1 subnets}}`;
    - the custom list kind is `"VirtualMachineList"`.
  - Objects, all in `team-a`:
    - `vm1` lists `a, b`;
    - `vm2` lists `c`;
    - `vm3` lists `b, b`.
  - Sub-tests, with namespace `"team-a"`:
    - target `"b"` gives `[]string{"VirtualMachine/vm1", "VirtualMachine/vm3"}`;
    - target `"d"` gives an empty result (`assertBlockers(t, got, nil)`).

- [ ] **Step 6: Run the test and confirm it fails**

  Run: `go test ./internal/webhook/ -run TestListDependents`

  Expected: a compile failure in `deletion_validator.go` (`Resolve` now
  returns `[]string`).

- [ ] **Step 7: Switch the comparison in `listDependents`**

  Replace `val := fieldpath.Resolve(...)` / `if val == targetName` with
  `if slices.Contains(fieldpath.Resolve(item.Object, entry.MatchedField.FieldPath), targetName)`,
  and add the `slices` import. Change nothing else in the function.

- [ ] **Step 8: Run the package tests and confirm they pass**

  Run: `go test ./internal/webhook/ ./internal/fieldpath/`

  Expected: `ok` for both.

- [ ] **Step 9: Check complexity and lint**

  Run:

  ```sh
  bin/go/golangci-lint run -c /private/tmp/claude-501/s/706956543395/scratchpad/cyclo.yml --max-issues-per-linter 0 --max-same-issues 0 --tests=false ./internal/fieldpath/... ./internal/webhook/...
  ```

  The scratch config enables only `gocyclo` with `min-complexity: 5`. If it is
  missing, recreate it.

  Expected:
  - no line for `internal/fieldpath`;
  - `listDependents` is still reported at exactly 7;
  - all other reports are unchanged from the baseline (`Handle` 11,
    `virtualWorkspaceClients` 6, `FindByTargetGVR` 6).

  Then run `make lint` and expect a clean result.

- [ ] **Step 10: Stage and hand over the commit**

  ```sh
  git add internal/fieldpath/ internal/webhook/deletion_validator.go internal/webhook/deletion_validator_test.go
  ```

  Command for the user: `gitcs 'feat(webhook): match dependents through list field paths'`

---

### Task 2: Allow `[*]` in `fieldRef.path` (API, generated schemas, docs)

**Files:**
- Modify: `api/v1alpha1/types.go:115-120`: the `FieldReference.Path` doc
  comment and `Pattern` marker.
- Modify: `api/v1alpha1/validation_test.go:119-145`
- Regenerate (`make manifests`):
  - `config/crds/dependencies.opendefense.cloud_dependencyrules.yaml`
  - `config/kcp/apiresourceschema-dependencyrules.dependencies.opendefense.cloud.yaml`
  - `config/kcp/apiexport-dependencies.opendefense.cloud.yaml`
  - their copies in `charts/dependency-controller/files/`
- Modify: `docs/architecture.md:330` (the `fieldRef.path` line) and
  `:346-351` ("Field Path Resolution")
- Modify: `docs/getting-started.md:774` (the "filters by field path" step)
- Modify: `README.md:79-80`

**Interfaces:**
- Consumes: Task 1's `Resolve` semantics, which the docs describe.
- Produces: a CRD that accepts
  `^\.?[a-zA-Z_][a-zA-Z0-9_]*(\[\*\])?(\.[a-zA-Z_][a-zA-Z0-9_]*(\[\*\])?)+$`.
  Task 3's fixture relies on this.

- [ ] **Step 1: Update the `fieldRef.path` case in `validation_test.go`**

  - Set `pattern` to the regex above.
  - Add to `valid`:
    - `".spec.subnetRefs[*].name"`
    - `".spec.subnetNames[*]"`
    - `".spec.nics[*].subnetRefs[*].name"`
    - `"spec.subnetRefs[*].name"`
  - Keep every existing `invalid` entry, and change the comment on
    `".spec[0].name"` to `// numeric index — only [*] is supported`.
  - Add to `invalid`:
    - `".spec.subnetRefs[].name"` (bare brackets)
    - `".spec.subnetRefs[0].name"` (numeric index)
    - `".spec.subnetRefs[*]name"` (no dot after the wildcard)
    - `".spec.subnetRefs.[*]"` (wildcard as its own segment)
    - `".spec.subnetNames[*][*]"` (double wildcard)
    - `".spec[*]"` (single segment)
    - `".spec.subnetRefs[?(@.name)].name"` (filter)

- [ ] **Step 2: Run the test and confirm it fails**

  Run: `go test ./api/v1alpha1/ -run TestCRDFieldValidation`

  Expected: FAIL, because the pattern differs from the generated CRD.

- [ ] **Step 3: Update `types.go`**

  - Set the `Pattern` marker to the regex above. MinLength and MaxLength stay
    unchanged.
  - Replace the doc comment's "Array indexing and wildcards are not
    supported" with text saying:
    - a segment may end in `[*]` to match every element of a list;
    - the rule blocks deletion if any element matches;
    - examples: `.spec.subnetRefs[*].name` and `.spec.subnetNames[*]`;
    - numeric indexes and filters are not supported.

- [ ] **Step 4: Regenerate the files and confirm the test passes**

  Run: `make generate manifests && go test ./api/v1alpha1/`

  Expected: `ok`. `git status` shows exactly the six generated files listed
  above. The APIResourceSchema `metadata.name` and the APIExport's `schema:`
  carry the same new `vYYMMDD-<hash>` prefix. Check that nothing else
  references the old name: `grep -rn v260504-f130a11 .` should return no
  hits.

- [ ] **Step 5: Update the docs**

  - `docs/architecture.md:346-351`:
    - `Resolve` returns all string values at a dot path;
    - `[*]` steps into list elements;
    - the webhook blocks when any value equals the deleted resource name;
    - link ADR-002.
  - `docs/architecture.md:330`: mention `[*]` for list references.
  - `README.md:79-80`: change the subnet example to
    `path: ".spec.subnetRefs[*].name"`.
  - `docs/getting-started.md:774`: add the list form in parentheses, e.g.
    "(or, for lists, `.spec.subnetRefs[*].name` containing `my-subnet`)".

- [ ] **Step 6: Run the checks**

  Run: `make lint && helm lint charts/dependency-controller`

  Expected: both clean.

- [ ] **Step 7: Stage and hand over the commit**

  ```sh
  git add api/ config/ charts/dependency-controller/files/ docs/architecture.md docs/getting-started.md README.md
  ```

  Command for the user: `gitcs 'feat(api): allow [*] list wildcard in fieldRef.path'`

---

### Task 3: Subnet fixtures plus integration and e2e coverage

**Files:**
- Create:
  - `test/fixtures/apiresourceschema-subnets.yaml`
  - `test/fixtures/subnet-my-subnet-a.yaml`
  - `test/fixtures/subnet-my-subnet-b.yaml`
  - `test/fixtures/subnet-free-subnet.yaml`
- Modify:
  - `test/fixtures/apiexport-network.test.io.yaml`
  - `test/fixtures/apiresourceschema-virtualmachines.yaml`
  - `test/fixtures/dependencyrule-vm-dependencies.yaml`
  - `test/fixtures/vm-my-vm.yaml`
  - `internal/controller/integration_test.go`: lines 94-97 (apply the
    schemas), plus a new `It` after the first one in "dependency lifecycle"
  - `test/e2e/suite_test.go:1061-1062` (apply the schemas)
  - `test/e2e/dependency_test.go`: a new `It` after "should block VPC
    deletion while a VM references it"

**Interfaces:**
- Consumes: Task 1 (webhook any-match) and Task 2 (the CRD accepts `[*]`).

- [ ] **Step 1: Add the fixtures**

  - `apiresourceschema-subnets.yaml`: copy `apiresourceschema-vpcs.yaml`
    with:
    - name `v1.subnets.network.test.io`;
    - kind `Subnet`, listKind `SubnetList`;
    - plural `subnets`, singular `subnet`;
    - `spec.cidr: string`.
  - `apiexport-network.test.io.yaml`: add a second resource entry:
    group `network.test.io`, name `subnets`, schema
    `v1.subnets.network.test.io`, `storage: {crd: {}}`.
  - `apiresourceschema-virtualmachines.yaml`: under `spec.properties`, add
    `subnetRefs`:

    ```yaml
    type: array
    items:
      type: object
      properties:
        name:
          type: string
    ```

  - `dependencyrule-vm-dependencies.yaml`: append a second dependency, the same
    as the first but with `resource: subnets` and
    `fieldRef.path: ".spec.subnetRefs[*].name"`. It must be appended: the e2e
    patch test edits `/spec/dependencies/0`, so vpcs has to stay at index 0.
  - `vm-my-vm.yaml`: add
    `subnetRefs: [{name: my-subnet-a}, {name: my-subnet-b}]`.
  - The three Subnet objects: `network.test.io/v1`, namespace `default`, and
    the CIDRs `10.0.1.0/24`, `10.0.2.0/24` and `10.0.9.0/24`.

- [ ] **Step 2: Apply the subnet schema in both suites**

  Apply `apiresourceschema-subnets.yaml` before the network APIExport:
  - in `integration_test.go`, in the network provider `applyFixtures` list;
  - in `suite_test.go:1061`, with a `kcpctl(... "apply", "-f", ...)` line.

- [ ] **Step 3: Add the integration case**

  Add `It("should block Subnet deletion while a VM lists it in subnetRefs")`.
  - Apply the three subnet fixtures to `consumer1Path`.
  - `envtest.Eventually` delete `subnet-my-subnet-b`:
    - if it succeeds or returns NotFound, recreate the subnet and retry;
    - it passes once `apierrors.IsForbidden(err)` holds and the message
      contains both `still referenced by` and `VirtualMachine/my-vm`.
  - Then
    `Expect(cli.Cluster(consumer1Path).Delete(ctx, loadFixture(".../subnet-free-subnet.yaml", nil))).To(Succeed())`.

  This `It` sits between "should block VPC deletion…" and "should allow VPC
  deletion after the dependent VM is deleted", while `my-vm` still exists.

- [ ] **Step 4: Add the e2e case**

  Add `It("should block Subnet deletion while a VM lists it in subnetRefs")`.
  - Apply the three subnet fixtures with `applyFixtureToWS(wsConsumer1, ...)`.
  - Use `waitFor(time.Minute, ...)` to delete `my-subnet-b`:
    - if it succeeds, recreate it and return an error;
    - pass once the output contains `still referenced by` and
      `VirtualMachine/my-vm`.
  - Then `waitFor(30*time.Second, ...)` until deleting `free-subnet` succeeds.

  Place it directly after "should block VPC deletion while a VM references it".

- [ ] **Step 5: Run the suites**

  Run: `make test`

  Expected: every suite passes, including the new integration `It`.

  Run: `make test-e2e`

  Expected: all specs pass. If a kind or kcp e2e environment isn't available
  locally, say so explicitly and leave e2e to CI. Do not report it as passed.

- [ ] **Step 6: Stage and hand over the commit**

  ```sh
  git add test/fixtures/ internal/controller/integration_test.go test/e2e/
  ```

  Command for the user: `gitcs 'test: cover subnetRefs list references in integration and e2e'`
