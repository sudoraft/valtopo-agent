# Docker image of the Valtopo agent. Build from the repository root: docker build -f packaging/Dockerfile .
# (.dockerignore keeps the build context to go.mod, go.sum, cmd/ and internal/.)
#
#   docker run -d --name valtopo-agent --restart unless-stopped \
#     --pid host --network host \
#     --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges \
#     -v /:/host:ro -v valtopo-agent:/var/lib/valtopo-agent \
#     -e VALTOPO_TOKEN_ID -e VALTOPO_TOKEN_SECRET \
#     ghcr.io/sudoraft/valtopo-agent:latest
#
# "-e NAME" without a value passes the variable from your shell (export it from your secret store first), so the
# Token Secret is not typed on the command line. The token variables are optional (standalone without them) and are
# used only for the first enrollment. The server accepts the token only from the IP addresses allowed on it in the
# panel: the address it sees, which is the public address when the host is behind NAT.
# On the first run the local UI password is printed once to "docker logs valtopo-agent".
#
# The agent runs as the unprivileged UID/GID 10001, not as root. What it needs from the host:
#   --pid host        the host's processes (processes, connections) and /host/proc/1/mountinfo (disk)
#   --network host    the host's interfaces and sockets (network, connections) and the UI on the host's 127.0.0.1
#   -v /:/host:ro     the disk collector measures every host filesystem with statfs on <mount point> under /host, so
#                     it needs the whole tree; the other collectors read /host/proc, /host/sys, /host/etc/{hostname,
#                     os-release,machine-id} and the package databases (/host/var/lib/dpkg, /host/lib/apk/db,
#                     /host/var/lib/pacman, the rpm database). The mount is read-only and, as UID 10001, the agent
#                     can read only what any unprivileged host user can (not /etc/shadow, not other users' 0600 files).
#                     If you can do without per-filesystem disk usage, mount only those paths instead of "/".
#
# Trade-offs of running as non-root (each opt-in below hands the container more power over the host; decide
# explicitly):
#   containers   The Docker socket is root:docker 0660 on the host, so UID 10001 cannot use it (a read-only bind
#                mount does not stop a socket connection, so this is what keeps the agent from the Docker API).
#                Either mount a read-only socket proxy that allows only GET /containers/json and
#                GET /containers/{id}/stats and set DOCKER_HOST=unix:///path/in/container (see docs/collectors.md),
#                or add "--group-add <gid of the host's docker group>". Docker group membership is ROOT-EQUIVALENT:
#                whoever can talk to the Docker API can start a privileged container with the host's / mounted.
#   connections  Process names of sockets that belong to other users need ptrace access (root + CAP_SYS_PTRACE);
#                without it those sockets are shown without a process name.
#   diskHealth   smartctl needs root, CAP_SYS_RAWIO and the disk devices (--user 0 --cap-add SYS_RAWIO
#                --device /dev/sda ...). That is close to root on the host; prefer the native install for SMART.
#   services     There is no systemd inside the container, so it reports "not supported".
#
# Upgrading from an image that ran as root: the files in the volume belong to root, so hand them over once:
#   docker run --rm -v valtopo-agent:/data alpine chown -R 10001:10001 /data
#
# Docker is for Linux hosts: Docker Desktop (macOS, Windows) runs the container in a VM, so the agent would monitor the
# VM and its UI would listen on the VM's loopback. With --network host Docker maps no ports; the UI is on the host's
# 127.0.0.1:7878. To open it from other machines, give the UI address as environment variables (or as flags after
# "run"), which win over config.yaml; any address other than loopback serves HTTPS only, to the allowed IPs only:
#   -e VALTOPO_UI_HOST=10.0.0.5 -e VALTOPO_UI_PORT=3001 -e VALTOPO_UI_ALLOWED_IPS=10.0.0.0/24,203.0.113.9
# The other local UI settings live in /var/lib/valtopo-agent/config.yaml inside the volume; to keep your own file
# outside it: -v ./config.yaml:/etc/valtopo-agent/config.yaml:ro -e VALTOPO_CONFIG=/etc/valtopo-agent/config.yaml
# The web UI (ui/) is already built into internal/localui/dist, so no Node toolchain is needed here.

# Base images are pinned by digest (the multi-platform index of the tag named before the "@"), so a moved or replaced
# tag cannot change what goes into the image. They are updated by hand.
FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
ARG COMMIT=
ARG SERVER_URL=https://agent.valtopo.com
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -buildid= -X github.com/sudoraft/valtopo-agent/internal/buildinfo.Version=${VERSION} -X github.com/sudoraft/valtopo-agent/internal/buildinfo.Commit=${COMMIT} -X github.com/sudoraft/valtopo-agent/internal/buildinfo.ServerURL=${SERVER_URL}" \
    -o /out/valtopo-agent ./cmd/valtopo-agent

FROM alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
# "apk upgrade" takes the security fixes (OpenSSL and the like) published after the base image was built.
# rpm reads the package list of RPM-based hosts (rpm --root /host); smartctl enables the optional SMART collector.
RUN apk upgrade --no-cache \
    && apk add --no-cache ca-certificates tzdata rpm smartmontools \
    && addgroup -S -g 10001 valtopo \
    && adduser -S -D -H -u 10001 -G valtopo -h /var/lib/valtopo-agent -s /sbin/nologin valtopo \
    && install -d -o 10001 -g 10001 -m 0700 /var/lib/valtopo-agent
ENV VALTOPO_DATA_DIR=/var/lib/valtopo-agent \
    HOST_ROOT=/host \
    HOST_PROC=/host/proc \
    HOST_SYS=/host/sys \
    HOST_ETC=/host/etc \
    HOST_VAR=/host/var \
    HOST_RUN=/host/run \
    HOST_DEV=/host/dev
COPY --from=build /out/valtopo-agent /usr/local/bin/valtopo-agent
# A new named volume takes the owner of this directory (10001), so the agent can write its database there.
VOLUME /var/lib/valtopo-agent
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/valtopo-agent"]
CMD ["run"]
