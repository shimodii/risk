# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# The binary is static and embeds migrations and the map, so the runtime
# image needs nothing else.
FROM scratch
COPY --from=build /out/server /server
USER 65532:65532
EXPOSE 8000
ENV LISTEN_ADDR=:8000
HEALTHCHECK --interval=10s --timeout=4s --start-period=20s --retries=5 CMD ["/server", "healthcheck"]
ENTRYPOINT ["/server"]
