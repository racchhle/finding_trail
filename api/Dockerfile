FROM projectdiscovery/httpx:v1.7.4@sha256:f7436aefffac7149610b8beb3b19939d2cb638c92a5936af0b2cb6d8f4b8efe0 AS httpx
FROM golang:1.26.11 AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /findingtrail .
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=httpx /usr/local/bin/httpx /usr/local/bin/httpx
COPY --from=httpx /lib/ld-musl-*.so.1 /lib/
COPY --from=build /findingtrail /findingtrail
EXPOSE 8081
ENTRYPOINT ["/findingtrail"]
