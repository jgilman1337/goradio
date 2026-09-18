# Stage 1: Build the frontend with bun
FROM oven/bun:1.4.2-alpine AS bun

# Stage 2: Build the server with golang
FROM golang:1.25-alpine AS build
COPY --from=bun /usr/local/bin/bun /usr/local/bin/bun
RUN apk add --no-cache \
	ca-certificates \
	git \
	make
WORKDIR /src
COPY . .
WORKDIR /src/public
RUN bun install --frozen-lockfile
WORKDIR /src
ENV CGO_ENABLED=0
RUN make build

# Stage 3: Copy the frontend and server binaries onto a slim Alpine image that has FFmpeg and ImageMagick
FROM alpine:3.24.2
RUN apk add --no-cache \
	ca-certificates \
	ffmpeg \
	font-dejavu \
	fontconfig \
	imagemagick \
	&& adduser -D -H -u 65532 goradio
WORKDIR /app
COPY --from=build /src/build/goradio /app/goradio
RUN chown goradio:goradio /app/goradio
USER goradio
EXPOSE 8080
ENTRYPOINT ["/app/goradio"]
