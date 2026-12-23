# Builds the backend binaries (api, worker, migrate) into one small image.
# Built from the repository root, since the backend uses the analysis module:
#   docker build -f backend/Dockerfile .
FROM golang:1.24-bookworm AS build
WORKDIR /src/backend
COPY analysis /src/analysis
COPY backend ./
# Completes go.sum for any module not yet recorded (commit the resulting go.sum).
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]
