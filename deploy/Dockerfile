# Stage 1: Build Web PWA
FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm ci || npm install
COPY web/ ./
RUN npm run build

# Stage 2: Build Go Signaling Server
FROM golang:1.26-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY pkg/ ./pkg/
COPY server/ ./server/
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/remotedesk-server ./server/cmd/server

# Stage 3: Minimal runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=go-builder /out/remotedesk-server /app/remotedesk-server
COPY --from=web-builder /src/web/dist /app/web/dist

ENV ADDR=:8080
ENV STATIC_DIR=/app/web/dist
EXPOSE 8080

ENTRYPOINT ["/app/remotedesk-server"]
