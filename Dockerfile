FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY ispman ./ispman
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/ispman ./ispman/cmd/ispman

FROM alpine:3.21

RUN apk add --no-cache ca-certificates wget \
    && adduser -D -H -s /sbin/nologin ispman

COPY --from=builder /out/ispman /usr/local/bin/ispman

USER ispman
EXPOSE 8080

HEALTHCHECK --interval=5s --timeout=3s --start-period=10s --retries=10 \
    CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/usr/local/bin/ispman"]
