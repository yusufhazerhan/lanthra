# Lanthra server image with the panel built in. Build from the repository root:
#   docker build -t lanthra .
#   docker run -d --name lanthra -p 127.0.0.1:4400:4400 -p 127.0.0.1:4318:4318 -v lanthra-data:/data lanthra
FROM --platform=$BUILDPLATFORM node:22-slim AS panel
WORKDIR /src
COPY . .
# Only the panel's dependencies; the example apps in the workspace are not needed.
RUN npm ci --workspace lanthra-ui --ignore-scripts --no-audit --no-fund && npm run build:ui

FROM --platform=$BUILDPLATFORM golang:1.27 AS server
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ .
COPY --from=panel /src/server/internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags="-s -w -X github.com/yusufhazerhan/lanthra/server/internal/api.Version=${VERSION}" \
    -o /out/lanthra ./cmd/lanthra && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /out/lanthra /lanthra
# A named volume takes the owner of this folder on first use, so the non-root user can write.
COPY --from=server --chown=65532:65532 /out/data /data
# Inside the container it listens on every interface; publish to 127.0.0.1 on the host only
# (see the run command above) unless LANTHRA_MODE=server.
ENV LANTHRA_BIND=0.0.0.0 \
    LANTHRA_DATA_DIR=/data \
    LANTHRA_IN_CONTAINER=1
VOLUME ["/data"]
EXPOSE 4400 4318
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s CMD ["/lanthra", "health"]
ENTRYPOINT ["/lanthra"]
