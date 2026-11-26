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

EXPOSE 8080
VOLUME ["/app/.ernest"]

# HEALTHCHECK is only carried into the image when it is built in docker format
# (docker buildx --output type=docker, or DOCKER_BUILDKIT=0). A BuildKit build
# with OCI output drops it with a warning and docker ps never shows a health
# state. Keep the check in the deploy path as well, so the guarantee does not
# depend on the builder (ernest-adv.5).
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
	CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1

CMD ["./ernest", "serve", "-p", "8080"]
