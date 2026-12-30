FROM golang:1.26.11 AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /findingtrail .
FROM ghcr.io/zaproxy/zaproxy@sha256:7aaa659b0d43078febd82e29bad112285c370727e86ab8340444220e17d9f0d2
COPY --from=build /findingtrail /findingtrail
COPY zap-passive.py /opt/findingtrail/zap-passive.py
ENTRYPOINT ["/findingtrail","zap-worker"]
