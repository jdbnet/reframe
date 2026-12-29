FROM node:26-alpine AS ui
WORKDIR /build/ui
COPY ui/package.json ui/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY ui/ ./
RUN npm run build

# Keep the Go version in step with go.mod. cgo is needed to write WebP.
FROM golang:1.27.5-trixie AS server
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=ui /build/ui/dist ./ui/dist
ARG VERSION=dev
RUN CGO_ENABLED=1 go build -trimpath \
  -ldflags="-s -w -X github.com/jdbnet/reframe/internal/version.Version=${VERSION}" \
  -o /reframe ./cmd/reframe

FROM debian:trixie-slim
# Pick up security fixes published since the base image was built.
RUN apt-get update && apt-get upgrade -y \
  && apt-get install -y --no-install-recommends ca-certificates curl ffmpeg tzdata \
       libheif-examples libheif-plugin-x265 libheif-plugin-aomenc mesa-va-drivers \
  && if [ "$(dpkg --print-architecture)" = amd64 ]; then apt-get install -y --no-install-recommends intel-media-va-driver libmfx-gen1.2; fi \
  && rm -rf /var/lib/apt/lists/* \
  && install -d -m 0700 -o 1000 -g 1000 /data \
  && install -d -o 1000 -g 1000 /media
LABEL org.opencontainers.image.title="Reframe" \
      org.opencontainers.image.description="Convert images, audio and video with one queue and watch folders." \
      org.opencontainers.image.licenses="GPL-3.0-or-later" \
      org.opencontainers.image.source="https://github.com/jdbnet/reframe"
COPY --from=server /reframe /usr/bin/reframe
ENV DATA_DIR=/data MEDIA_ROOTS=/media TZ=Europe/London
VOLUME /data
EXPOSE 8080
USER 1000:1000
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD curl -fsS -o /dev/null "http://127.0.0.1:${PORT:-8080}/healthz" || exit 1
ENTRYPOINT ["reframe"]
