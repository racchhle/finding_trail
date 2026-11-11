FROM golang:1.26.11 AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /findingtrail .
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /findingtrail /findingtrail
EXPOSE 8081
ENTRYPOINT ["/findingtrail"]