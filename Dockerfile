FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=${GOARCH:-amd64} \
	go build -trimpath -ldflags="-s -w" -o /out/ernest .

FROM alpine:3.21

RUN apk add --no-cache \
	ca-certificates \
	tzdata \
	&& addgroup -g 10001 -S ernest \
	&& adduser -u 10001 -S -D -G ernest -h /app ernest

WORKDIR /app

COPY --chown=ernest:ernest . /app
COPY --from=builder --chown=ernest:ernest /out/ernest /app/ernest

RUN mkdir -p /app/.ernest \
	&& chown -R ernest:ernest /app

USER ernest

ENV ERNEST_PORT=8080
# Pin the room database to the volume. Without this the code would use
# $HOME/.local/share/ernest, which is not writable for uid 10001, and the
# service would silently run without persistence.
ENV ERNEST_DB_PATH=/app/.ernest/ernest.sqlite

EXPOSE 8080
VOLUME ["/app/.ernest"]

# No HEALTHCHECK on purpose: the builder here uses the containerd image store
# and writes OCI media types, and OCI images cannot carry a health check. Docker
# drops the directive with a warning and `docker inspect` then has no
# Healthcheck field at all, whether or not --load is used (ernest-adv.5).
# The health check lives where it takes effect: compose `healthcheck:` plus the
# curl on /healthz in the deploy path.

CMD ["./ernest", "serve", "-p", "8080"]
