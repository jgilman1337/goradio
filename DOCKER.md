# Shipping a goradio image

Build on a capable host. Bun and the Go toolchain exist only in discarded
Dockerfile stages; the shipped image is Alpine plus FFmpeg, ImageMagick, and a
static `goradio` binary.

From the repository root, tag the image with the contents of `VERSION`. That
tag must match `image:` in `docker-compose.example.yml` (`goradio:` plus the
same version string):

```sh
docker build -t "goradio:$(tr -d '[:space:]' < VERSION)" .
```

On an ARM builder targeting an x86_64 box:

```sh
docker build --platform linux/amd64 -t "goradio:$(tr -d '[:space:]' < VERSION)" .
```

Export a single file, copy it to the target, then load. gzip is optional but
shrinks the transfer; `docker load` reads uncompressed tar from stdin. Run the
`save` and `scp` lines on the builder; run `docker load` on the target with
the same filename.

```sh
docker save "goradio:$(tr -d '[:space:]' < VERSION)" | gzip > "goradio-$(tr -d '[:space:]' < VERSION).tar.gz"
scp "goradio-$(tr -d '[:space:]' < VERSION).tar.gz" user@host:
gzip -dc "goradio-$(tr -d '[:space:]' < VERSION).tar.gz" | docker load
```

On the target, start from a copied compose file and do not pass `--build`
(that would compile on the old CPU). `image:` must be `goradio:` plus the
version from `VERSION`, matching the tag from `docker build` / `docker load`.

```sh
docker compose up -d
```

Prefix env vars do not enter the build container by themselves. For a
~2009-era 64-bit CPU, set `GOAMD64=v1` (original amd64 / SSE2) and pass
`--build-arg GOAMD64` with no value so Docker copies it from the host:

```sh
GOAMD64=v1 docker build --build-arg GOAMD64 -t "goradio:$(tr -d '[:space:]' < VERSION)" .
```

Omit both to use the Go image default.
