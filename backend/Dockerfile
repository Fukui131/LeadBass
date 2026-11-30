# syntax=docker/dockerfile:1
FROM golang:1.27.4-bookworm AS development

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

EXPOSE 8080
CMD ["sh", "-c", "go build -o /tmp/leadbass-api ./cmd/api && exec /tmp/leadbass-api"]

FROM development AS build
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/api

FROM scratch AS production
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/api /api
ENV APP_ENV=production
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/api"]
