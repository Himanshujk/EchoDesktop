# Contributing to Echo Music Desktop

Thank you for helping improve **Echo Music Desktop**, the native desktop client for [Echo Music](https://github.com/EchoMusicApp/Echo-Music).

## Development Setup

1. Install **Go 1.27+** (matching `go.mod`).
2. Clone the repository:
   ```bash
   git clone https://github.com/EchoMusicApp/Desktop.git
   cd Desktop
   ```
3. Run the app in development mode or run the test suite:
   ```bash
   go test ./...
   ```
4. If you need bundled `yt-dlp`, `ffmpeg`, and `QuickJS` locally:
   ```bash
   ./scripts/fetch-tools.sh darwin-arm64
   ```
5. On a Mac, build the app and install or update it in `/Applications` in one step:
   ```bash
   make mac-install   # builds, quits the running app, replaces it, reopens it
   make mac-build     # only builds, into dist/
   ```
   Run `make help` for options. Your settings and data are never touched.

## Releasing an update (maintainers)

Installed copies update themselves from the GitHub releases of the repo named in `mygo.json`
(`updates.github`), and accept only updates signed with the secret key that matches
`updates.publicKey` there. Settings → About & Support → Updates checks once a day and offers to
install and relaunch; it shows why when a build cannot update itself (development builds).

1. Bump `version`, `versionCode` and the two `CFBundle*` strings in `mygo.json`, commit, and push `main`.
2. `make mac-publish` builds the app, signs the update with the Keychain item `echo-music-update-key`,
   and uploads it as a **draft** release. It refuses on uncommitted or unpushed work and when the
   version is already published.
3. Review the draft, then publish it: `gh release edit v<version> --draft=false`.

The key pair comes from `go tool mygo keygen`. Keep the secret in the Keychain (never in the repo) and
back it up: losing it strands every installed copy, since they trust only that public key. A build
made with another public key never accepts these releases.

## Code Style & Checks

- Format all Go code with `gofmt`.
- Run `go vet ./...` and `go test ./...` before opening a pull request.
- If `golangci-lint` is installed, run `golangci-lint run` (configured via `.golangci.yml`).
- Keep changes focused and add tests for new behavior where practical.

## Pull Requests

1. Fork the repository and create a branch from `main`.
2. Make your changes and verify tests pass on your platform.
3. Open a pull request describing what changed and why.
