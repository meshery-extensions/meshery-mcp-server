# Installation

meshery-mcp-server can be installed from source, from pre-built binaries, or as
a Docker image. All installation methods produce a binary that connects to a
Meshery server via HTTP(S) using the `MESHERY_SERVER_URL` and
`MESHERY_API_TOKEN` environment variables.

## Prerequisites

- **Go 1.27.1 or newer** (as declared in [`go.mod`](../go.mod)) — required for
  building from source
- **Docker** — required for the container image
- **cosign** (optional) — required for verifying signatures on release artifacts

## Install from source

Clone the repository and build with `make`:

```sh
git clone https://github.com/meshery-extensions/meshery-mcp-server.git
cd meshery-mcp-server
make build           # writes bin/meshery-mcp-server
```

The binary is built with `-ldflags` that embed the version and commit SHA from
git tags. The version is displayed in the startup log line.

## Install pre-built binaries

Pre-built binaries are published as GitHub Release assets for every tagged
release (`v0.1.0` and later). Download the appropriate archive for your
platform from the [Releases page](https://github.com/meshery-extensions/meshery-mcp-server/releases).

Each release includes:

- `meshery-mcp-server_<version>_Linux_x86_64.tar.gz`
- `meshery-mcp-server_<version>_Linux_arm64.tar.gz`
- `meshery-mcp-server_<version>_Darwin_x86_64.tar.gz`
- `meshery-mcp-server_<version>_Darwin_arm64.tar.gz`
- `meshery-mcp-server_<version>_Windows_x86_64.zip`

Verify the checksums against `checksums.txt`, and verify the signature with
Cosign if available:

```sh
# Verify checksums
sha256sum -c checksums.txt

# Verify signature (requires cosign)
cosign verify \
  ghcr.io/meshery-extensions/meshery-mcp-server@<digest> \
  --certificate-identity-regexp='^https://github.com/meshery-extensions/meshery-mcp-server/.github/workflows/release.yml@refs/tags/v.*$' \
  --certificate-issuer=https://token.actions.githubusercontent.com
```

## Install as a container image

The Docker image is published to
[ghcr.io/meshery-extensions/meshery-mcp-server](https://github.com/meshery-extensions/meshery-mcp-server/pkgs/container/meshery-mcp-server)
for every release tag.

```sh
docker pull ghcr.io/meshery-extensions/meshery-mcp-server:v0.1.0
```

Run the image over stdio:

```sh
docker run -i --rm \
  --add-host=host.docker.internal:host-gateway \
  -e MESHERY_SERVER_URL=http://host.docker.internal:9081 \
  -e MESHERY_API_TOKEN \
  ghcr.io/meshery-extensions/meshery-mcp-server:v0.1.0
```

The image runs as a non-root user (UID 65532) and is built from
[`Dockerfile.release`](../Dockerfile.release) around the GoReleaser-built
`CGO_ENABLED=0` binary, for a static, minimal
runtime image.

## Verify the installation

Run the binary with `--version` to confirm it starts correctly:

```sh
meshery-mcp-server --version
# meshery-mcp-server v0.1.0 (commit <sha>)
```

Without arguments the binary serves MCP over stdio and waits for a client;
it does not exit on its own.

## Next steps

Once the server is running, connect an MCP client such as Claude Desktop using
the configuration described in [docs/config.md](config.md#from-an-ai-app-mcp-client).
