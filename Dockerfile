FROM node:24-trixie-slim AS web
RUN --mount=type=secret,id=builder_ca \
    --mount=type=bind,source=frontend,target=/src \
    cp -R /src /build && cd /build \
 && if [ -f /run/secrets/builder_ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/builder_ca; fi \
 && npm ci && npm run build

# Mount just the Go toolchain. Compile CGO against the same libc as the runtime.
FROM debian:trixie-slim AS server
RUN --mount=type=secret,id=builder_ca \
    --mount=type=bind,from=golang:1.26.12-alpine,source=/usr/local/go,target=/usr/local/go \
    --mount=type=bind,source=backend,target=/src \
    apt-get update && apt-get install -y --no-install-recommends gcc libc6-dev ca-certificates \
 && if [ -f /run/secrets/builder_ca ]; then export SSL_CERT_FILE=/run/secrets/builder_ca; fi \
 && cd /src && CGO_ENABLED=1 /usr/local/go/bin/go build -trimpath -mod=readonly -o /penggit ./cmd/penggit

FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates git curl \
 && rm -rf /var/lib/apt/lists/* \
 && install -d -m 0700 -o 1000 -g 1000 /data
WORKDIR /app
RUN --mount=type=bind,from=server,source=/penggit,target=/build/penggit \
    --mount=type=bind,from=web,source=/build/dist,target=/build/dist \
    --mount=type=bind,source=assets,target=/build/assets \
    install -m 0755 /build/penggit /usr/local/bin/penggit \
 && mkdir frontend && cp -R /build/dist frontend/dist \
 && cp -R /build/assets assets && chmod -R a+rX frontend assets
ENV PENGGIT_BIND=0.0.0.0 PENGGIT_PORT=8080 PENGGIT_DATA_DIR=/data
USER 1000:1000
EXPOSE 8080
HEALTHCHECK --interval=20s --timeout=4s --start-period=10s --retries=3 \
 CMD curl -fsS "http://127.0.0.1:${PENGGIT_PORT}/healthz" || exit 1
ENTRYPOINT ["/usr/local/bin/penggit"]
