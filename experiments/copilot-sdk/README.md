# Copilot SDK — H5.C probe

This optional module is separate from Gear and is not installed with it. It is a diagnostic for the official SDK v1.0.13, not an integration of the Gear agent loop. No workspace prompt, files, tools, MCP or Gear database are supplied. ModeEmpty and explicit tool denial are defense in depth, not an OS sandbox.

## Build and run

From this directory, with Go 1.26.4 and a supported Copilot runtime installed according to the [SDK documentation](https://pkg.go.dev/github.com/github/copilot-sdk/go@v1.0.13):

- Run `go build -mod=mod ./...` (dependency checksums are generated locally; the experimental module is not yet release-pinned transitively).
- Supply an authorized SDK-compatible GitHub token in the environment variable YG2_COPILOT_TOKEN using a secure local mechanism. Do not place it in commands, logs, or commits. The SDK receives only this explicit token; no BYOK provider is configured.
- Run `go run -mod=mod . -authorized` for auth and catalog.
- After choosing a concrete model from that catalog, run `go run -mod=mod . -authorized -model MODEL` for a fixed smoke prompt. It may consume the authorized account's Copilot allowance.

The SDK may need a compatible runtime path or bundler setup as specified in its documentation. Record SDK/runtime version, OS, account modality (not token), selected model, success/error and cancellation observations. No live test is performed in CI; CI compiles and vets only.

## Production integration gate

Copilot CLI owns tool rounds, not Gear. Before enabling a profile in the TUI, demonstrate a compatible external-runtime contract: deny all built-in/MCP tools, route custom tools through Gear approval and checkpointing, account for every model call, cancel and clean up reliably, persist/recover without duplicate effects, and isolate credentials/session identity. No silent fallback. Keep this experimental until the gates are met. Reference: https://docs.github.com/en/copilot/how-tos/copilot-sdk/features/agent-loop
