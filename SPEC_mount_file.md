# SPEC: mount single-file bind sources with `msb --mount-file`

Repository: `devsy-org/devsy-provider-microsandbox` (Go). Issue: #98.

Read `AGENTS.md` in the repository first. It sets the tooling (`mise`), test style
(`testify/suite`), package layout, behaviour rules and PR rules. This spec does not repeat them.

## Problem

A devcontainer bind mount whose source is a regular file makes `RunImage` fail:

```
msb run: error: mount-dir source is not a directory: ***
```

`mountArgs` in `internal/msb/args.go` emits `--mount-dir` for every bind mount
(`case m.Source != ""`). `msb` rejects a non-directory source for `--mount-dir` on purpose. For a
file it has `--mount-file SOURCE:DEST[:OPTIONS]`, an isolated single-file virtiofs backend
(superradcompany/microsandbox#1464, merged 2026-08-26). It takes the same option syntax as
`--mount-dir` (`ro`, `stat-virt=`, `host-perms=`, `uid=`/`gid=`). See `docs/sandboxes/volumes.mdx`
in microsandbox. msb 0.8.4 has the flag (`msb run --help`).

## Required behaviour

1. A bind mount whose resolved host source is a regular file is passed as
   `--mount-file <source>:<target>[:<options>]`. Options are built by the existing
   `bindMountSpec` / `mountOptions`, so `readonly` still becomes `ro`.
2. A bind mount whose source is a directory is passed as `--mount-dir`, unchanged.
3. A source that does not exist stays on `--mount-dir`, so `msb` keeps reporting it as it does
   today.
4. A source that is neither a regular file nor a directory (socket, device, FIFO) keeps today's
   behaviour (`--mount-dir`, `msb` rejects it). Do not add new support for those.
5. Named volumes and tmpfs mounts are unchanged.

## Design

- Decide the kind of a mount where host paths are already resolved: `resolveHostMounts` in
  `internal/msb/mounts.go`. It runs in `Client.Create` (`internal/msb/cli.go`) and its errors are
  already redacted there. `os.Stat` the resolved source and record the result on the mount, for
  example as a new field `File bool` on `msb.Mount` (`internal/msb/types.go`).
- `mountArgs` stays a pure function. It picks `--mount-file` or `--mount-dir` from that field and
  does not touch the filesystem, so the argument tests need no files.
- Stat errors other than "not exist" are returned like the existing `EvalSymlinks` errors. Bind
  source values must stay redacted in every error (see `bindSourceValues` and the redaction rules
  in `AGENTS.md`).
- `msb inspect --format json` (`internal/msb/inspect.go`, `inspectedMounts`) maps only the types
  `Bind`, `Tmpfs` and `Named`. Find out what type msb reports for a file mount (msb source:
  `crates/`, or a real VM). If it is a different type, map it to a bind `Mount` so that the
  mount is still reported (`containerMounts` in `internal/server/runtime.go`).

## Minimum msb version

`MinimumVersion` in `internal/msb/version.go` is 0.7.13, also named in `AGENTS.md` and `README.md`.
Find out from the microsandbox releases or tags which release first shipped `--mount-file` with
`SingleFileFs` (#1464). Do not guess.

- If 0.7.13 has it: no version change.
- If not: propose in the PR description either raising `MinimumVersion` (and the docs that name
  it), or a clear error only when a file mount is requested on an older msb. Respect the rules in
  `AGENTS.md`: version checks apply only during provisioning, and `Info` must not change
  capabilities based on the version probe. Leave the choice to the maintainers if unclear.

## Tests

Unit tests (`internal/msb`, `testify/suite` for new tests, no `msb` runtime):

- `mountArgs`: a file mount gives `--mount-file src:dst`; read-only gives `src:dst:ro`; a
  directory mount still gives `--mount-dir` (update `TestMountArgsAndNamedVolumes`).
- `resolveHostMounts` with a temporary directory: a regular file sets the file kind; a directory
  does not; a missing source does not and returns no error; a symlink to a file resolves and sets
  the file kind.
- `inspectedMounts`: the msb type for file mounts, if it differs from `Bind`.
- Tests must pass on Linux, macOS and Windows (CI runs all three): use `t.TempDir()` and
  `filepath`, no hard-coded Unix paths for files you create.

Real VM check (needs KVM, see "Real VM tests" in `AGENTS.md`), to be done by a human if the agent
has no KVM: a workspace with

```json
"mounts": [
  "source=${localWorkspaceFolder}/.git/config,target=${containerWorkspaceFolder}/.git/config,type=bind,readonly"
]
```

starts; inside it `.git/config` is readable, `test -w .git/config` fails, and writing to it fails.

## Out of scope

- The built-in microsandbox driver in `devsy-org/devsy` (`pkg/driver/microsandbox`) has the same
  code. `AGENTS.md` says not to change the built-in provider from here. Mention it in the PR
  description only.
- Other mount options, quota (`quota=`), and mount types.

## Done when

- `mise run test`, `mise run lint` and `mise run pre-commit` pass.
- One Conventional Commit, for example `fix(msb): mount single-file bind sources with --mount-file`.
- A draft PR that links the issue, states the minimum-version finding with its source, and lists
  what was tested (unit tests, and whether a real VM check was done).
- No merge, release or push to `main` without human authorization.
