# NodeAtlas — Go backend
# Multi-stage, multi-arch (linux/amd64 + linux/arm64).
# Pure Go + CGO_ENABLED=0, so the same Dockerfile builds for both arches.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/nodeatlas .

FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata chromium xvfb fluxbox x11vnc novnc websockify xdotool scrot font-noto-cjk
WORKDIR /app
COPY --from=builder /out/nodeatlas /app/nodeatlas
COPY public/ /app/public/
RUN mkdir -p /app/data
EXPOSE 9999
CMD ["/app/nodeatlas"]
