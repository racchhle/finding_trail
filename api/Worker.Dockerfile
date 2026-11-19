FROM projectdiscovery/nuclei:v3.11.1@sha256:582d5546902e67052097cb2d07296c642d50a1afc5e44623cb038845df9a32eb AS nuclei
FROM projectdiscovery/httpx:v1.7.4@sha256:f7436aefffac7149610b8beb3b19939d2cb638c92a5936af0b2cb6d8f4b8efe0 AS httpx
FROM golang:1.26.11 AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /findingtrail .
FROM build AS test
COPY --from=httpx /usr/local/bin/httpx /usr/local/bin/httpx
COPY --from=httpx /lib/ld-musl-*.so.1 /lib/
COPY --from=nuclei /usr/local/bin/nuclei /usr/local/bin/nuclei
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=httpx /usr/local/bin/httpx /usr/local/bin/httpx
COPY --from=httpx /lib/ld-musl-*.so.1 /lib/
COPY --from=build /findingtrail /findingtrail
COPY --from=nuclei /usr/local/bin/nuclei /usr/local/bin/nuclei
COPY scan-templates /opt/findingtrail/templates
ENTRYPOINT ["/findingtrail","scan-worker"]
