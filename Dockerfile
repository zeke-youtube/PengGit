FROM node:24-trixie-slim AS web
WORKDIR /build
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.26.12-trixie AS server
WORKDIR /build
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=1 go build -trimpath -mod=readonly -o /penggit ./cmd/penggit

FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates git curl \
 && rm -rf /var/lib/apt/lists/* \
 && install -d -m 0700 -o 1000 -g 1000 /data
WORKDIR /app
COPY --from=server /penggit /usr/local/bin/penggit
COPY --from=web /build/dist/ frontend/dist/
COPY assets/branding/ assets/branding/
COPY assets/favicon/ assets/favicon/
COPY assets/icons/ assets/icons/
COPY assets/additional/ assets/additional/
# Source trees checked out under a restrictive umask may be owner-readable only.
RUN chmod -R a+rX frontend assets
ENV PENGGIT_BIND=0.0.0.0 PENGGIT_PORT=8080 PENGGIT_DATA_DIR=/data
USER 1000:1000
EXPOSE 8080
HEALTHCHECK --interval=20s --timeout=4s --start-period=10s --retries=3 \
 CMD curl -fsS "http://127.0.0.1:${PENGGIT_PORT}/healthz" || exit 1
ENTRYPOINT ["/usr/local/bin/penggit"]
