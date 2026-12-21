# syntax=docker/dockerfile:1.7
# Built only by GitHub Actions (.github/workflows/ci.yml). Base images are
# pinned by tag and multi-arch index digest; Dependabot proposes updates.

# --- Dashboard (embedded into the server binary) ---
FROM --platform=$BUILDPLATFORM node:24-alpine@sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
COPY internal/webui/dist/.gitkeep /src/internal/webui/dist/.gitkeep
RUN npm run build

# --- Server: static binary, cross-compiled on the build platform ---
FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS server
ARG VERSION=dev
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY --from=web /src/internal/webui/dist ./internal/webui/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" -o /out/focus ./cmd/focus \
 && mkdir -p /out/data

# --- Runtime: distroless static, non-root, no shell ---
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
ARG VERSION=dev
LABEL org.opencontainers.image.title="focus" \
      org.opencontainers.image.description="Home-network screen-time limiter (shadow mode)" \
      org.opencontainers.image.source="https://github.com/mrRedSun/focus" \
      org.opencontainers.image.version="${VERSION}"
COPY --from=server /out/focus /usr/local/bin/focus
COPY --from=server --chown=65532:65532 /out/data /data
ENV FOCUS_LISTEN=:8080 \
    FOCUS_DATABASE=/data/focus.db
EXPOSE 8080
VOLUME ["/data"]
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD ["/usr/local/bin/focus", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/focus"]
CMD ["serve"]
