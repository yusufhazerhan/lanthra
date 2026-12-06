# Lanthra server image. The panel ships only inside the released server binaries, so the image
# takes the binary from its npm package (@lanthra/server-linux-*) rather than compiling server/.
#   docker build -t lanthra .
#   docker run -d --name lanthra -p 127.0.0.1:4400:4400 -p 127.0.0.1:4318:4318 -v lanthra-data:/data lanthra
FROM --platform=$BUILDPLATFORM node:22-slim AS fetch
ARG TARGETARCH
ARG LANTHRA_VERSION=0.1.0
WORKDIR /x
# Docker says amd64 where npm says x64.
RUN arch=$([ "$TARGETARCH" = "amd64" ] && echo x64 || echo "$TARGETARCH") \
 && npm pack "@lanthra/server-linux-${arch}@${LANTHRA_VERSION}" --silent \
 && tar -xzf ./*.tgz \
 && install -D -m 0755 package/bin/lanthra-server /out/lanthra \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=fetch /out/lanthra /lanthra
# A named volume takes the owner of this folder on first use, so the non-root user can write.
COPY --from=fetch --chown=65532:65532 /out/data /data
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
