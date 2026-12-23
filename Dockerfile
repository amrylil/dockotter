# Stage 1: Build Svelte/Vite/Tailwind Web UI
FROM --platform=$BUILDPLATFORM node:22-alpine AS ui
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: Build static Go binary with embedded UI
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder
WORKDIR /src
ENV GOTOOLCHAIN=auto
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=ui /src/web/dist ./web/dist

ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown
ARG TARGETOS
ARG TARGETARCH

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -ldflags="-s -w -X github.com/amrylil/dockpilot/internal/version.Version=${VERSION} -X github.com/amrylil/dockpilot/internal/version.Commit=${COMMIT} -X github.com/amrylil/dockpilot/internal/version.BuildDate=${BUILD_DATE}" \
    -o /out/panel ./cmd/panel

# Stage 3: Minimal runtime with Docker CLI, Compose plugin, and Git
FROM alpine:3.21
RUN apk add --no-cache docker-cli docker-cli-compose git ca-certificates tzdata
COPY --from=builder /out/panel /usr/local/bin/panel
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/panel"]
