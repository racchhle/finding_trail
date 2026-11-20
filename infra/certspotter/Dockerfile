FROM golang:1.26-alpine AS build
RUN CGO_ENABLED=0 go install software.sslmate.com/src/certspotter/cmd/certspotter@v0.26.2 && \
    CGO_ENABLED=0 go install software.sslmate.com/src/certspotter/cmd/certspotter-metrics@v0.26.2

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && mkdir /state /metrics && chown 65534:65534 /state /metrics
COPY --from=build /go/bin/certspotter* /usr/local/bin/
ENV HOME=/tmp
USER 65534:65534
