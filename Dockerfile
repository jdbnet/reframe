FROM node:26-bookworm AS frontend
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json frontend/
COPY frontend frontend
WORKDIR /src/frontend
RUN npm ci && npm run build

FROM golang:1.27.4-bookworm AS builder
WORKDIR /src
ARG APP_VERSION=dev
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/internal/httpapi/dist ./internal/httpapi/dist
RUN CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -tags server -ldflags "-s -w -X github.com/jdbnet/reframe/internal/version.Version=${APP_VERSION}" -o /out/reframe ./cmd/reframe

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg ca-certificates tzdata gosu \
    && rm -rf /var/lib/apt/lists/*
COPY --from=builder /out/reframe /usr/bin/reframe
COPY docker/entrypoint.sh /entrypoint.sh
RUN chmod 0755 /entrypoint.sh
EXPOSE 8080
ENTRYPOINT ["/entrypoint.sh"]
CMD ["serve"]
