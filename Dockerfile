# Stage 1: Build the embedded player with bun (this image already has libstdc++).
FROM oven/bun:1.4.2-alpine AS bun
WORKDIR /src/public
COPY public/package.json public/bun.lock ./
RUN bun install --frozen-lockfile
COPY public/ ./
RUN bun run build

# Stage 2: Embed public/dist and compile the Go server.
FROM golang:1.25-alpine AS build
RUN apk add --no-cache \
	ca-certificates \
	git \
	make
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
	go mod download
COPY . .
COPY --from=bun /src/public/dist /src/public/dist
ARG GOAMD64
ENV CGO_ENABLED=0
RUN --mount=type=cache,target=/go/pkg/mod \
	--mount=type=cache,target=/root/.cache/go-build \
	if [ -z "$GOAMD64" ]; then unset GOAMD64; fi && \
	make build-backend

# Stage 3: Runtime with FFmpeg and ImageMagick.
FROM alpine:3.24.2
RUN apk add --no-cache \
	ca-certificates \
	ffmpeg \
	font-dejavu \
	fontconfig \
	imagemagick \
	yt-dlp \
	&& adduser -D -u 65532 goradio \
	&& mkdir -p /home/goradio/.cache/fontconfig /var/cache/fontconfig \
	&& fc-cache -f \
	&& chown -R goradio:goradio /home/goradio /var/cache/fontconfig
WORKDIR /app
COPY --from=build /src/build/goradio /app/goradio
RUN chown goradio:goradio /app/goradio
USER goradio
ENV GORADIO_WORDMARK_FONT=DejaVu-Sans
ENTRYPOINT ["/app/goradio"]
