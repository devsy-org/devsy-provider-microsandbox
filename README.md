# MicroSandbox Provider for Devsy

> Development has moved to [devsy-org/providers](https://github.com/devsy-org/providers/tree/main/microsandbox). This repository only hosts releases. Open issues and pull requests there.

Run Devsy workspaces in MicroSandbox microVMs.

External provider requires msb 0.7.13+. Built-in Devsy driver requires 0.7.2+ for provisioning, 0.7.7+ for recreate. The SDK upgrades the `MSB_HOME` database; update msb and provider together because older versions cannot use it.

Devsy 1.24.0+ supports the short name:

```sh
devsy provider add microsandbox
```

If the deprecated built-in provider already uses `microsandbox`, add `--name microsandbox-external`. Existing configurations are not migrated.

Empty/whitespace-only `MSB_PATH` and `MSB_LIBKRUNFW_PATH` use runtime discovery; select both paths together. Blank `MSB_HOME`, `MSB_CONFIG_PATH`, and `MSB_AGENTD_PATH` use MicroSandbox defaults.

Platforms: linux amd64/arm64, darwin arm64, windows amd64.

See [website documentation](https://devsy.sh/docs/managing-providers/microsandbox) and [contributor guidance](https://github.com/devsy-org/providers/blob/main/microsandbox/AGENTS.md).

## Podman image builds

Docker is the default image builder. To use Podman instead:

```sh
devsy provider set microsandbox --option MICROSANDBOX_IMAGE_BUILDER=podman
devsy workspace up /absolute/path/to/project --provider microsandbox --ide none
```

Use `microsandbox-local` instead for the local development provider. The option
also accepts an executable path, without flags.

Keep connection and environment settings consistent so builds and imports use
the same Podman image store. When using rootless Podman, do not use `sudo`:
rootful Podman has a separate image store.

Before pulling an image that Devsy did not build, the provider checks for a
local copy with `image inspect`. That check times out after 5 seconds. With the
default `docker`, any failed check falls back to the registry. With any other
value, only a missing image falls back; other failures, including a timeout,
fail the workspace. Start Podman, or `podman machine` on macOS, before running
a workspace.

Registry fallback uses Docker-compatible credentials and can ignore Podman's
login file when a Docker configuration exists. For private images authenticated
with `podman login`, run `podman pull registry.example.com/team/image:tag`
before starting the workspace. The provider then imports the local image.

No Docker installation or compatibility symlink is needed. Podman builds images
on the host; workspaces still run in MicroSandbox microVMs. Compose is not supported.

## Provider diagnostics

The provider uses the SDK logger for startup diagnostics on stderr and keeps stdout for the plugin protocol. `DEVSY_LOG_LEVEL` selects `error`, `warn`, `info`, `debug`, or `trace`. When `DEVSY_LOG_LEVEL` is unset or empty, `DEVSY_DEBUG=true` selects `debug`. `DEVSY_LOG_FORMAT` selects `json`, `text`, `plain`, `logfmt`, or `auto`. Startup defaults to JSON at `info`. Invalid settings generate a warning and fall back to the default for that setting. Startup configuration errors are available through the provider RPC.

## Local development

The source moved to devsy-org/providers. See [Local development](https://github.com/devsy-org/providers/blob/main/microsandbox/README.md#local-development) there.

## License

[MPL-2.0](LICENSE).
