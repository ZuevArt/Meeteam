FROM node:22-bookworm-slim@sha256:e9f565d32859f0cbfb52125eafe8be39390f24dac302dc3cdf566e8ba3ab21ee AS web
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build
FROM golang:1.24-bookworm@sha256:1a6d4452c65dea36aac2e2d606b01b4a029ec90cc1ae53890540ce6173ea77ac AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server && CGO_ENABLED=0 go build -o /out/worker ./cmd/worker && CGO_ENABLED=0 go build -o /out/manage ./cmd/manage
FROM debian:bookworm-slim@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc AS setup
COPY --from=go /out/manage /usr/local/bin/meeteam-manage
WORKDIR /workspace
ENTRYPOINT ["/usr/local/bin/meeteam-manage", "setup"]

FROM debian:bookworm-slim@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates chromium curl postgresql-client && rm -rf /var/lib/apt/lists/* && useradd -m -u 10001 meeteam
WORKDIR /app
COPY --from=go /out/ /app/
COPY --from=web /src/web/dist /app/web/dist
RUN mkdir -p /app/data/backups && chown -R meeteam:meeteam /app
USER meeteam
ENV CHROME_BIN=/usr/bin/chromium WEB_DIST=/app/web/dist
EXPOSE 8080
CMD ["/app/server"]
