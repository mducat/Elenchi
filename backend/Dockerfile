# Builds the three backend binaries (api, worker, migrate) into one small image.
FROM golang:1.24-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY . .
# Completes go.sum for any module not yet recorded (commit the resulting go.sum).
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]
