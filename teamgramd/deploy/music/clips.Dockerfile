# The downloader of the music videos of the Music section (app/ops/musicclips,
# task 155, ADR 0077 §10, docs/ops/music.md). Its own image: yt-dlp, the
# JavaScript engine it needs for YouTube and ffmpeg, which nothing else uses
# together.
#
# yt-dlp and deno are the official release files, pinned by version and
# SHA-256 (the digests of the release pages on GitHub). YouTube breaks yt-dlp
# every few weeks; a new version is a new pin here and a new image
# (docs/ops/music.md, "Обновление закреплённых версий"). The program never
# updates itself.
FROM golang:1.27.5-trixie@sha256:523e75d7317f946a01ec5c2be132f9b54a7440a23c82cc1c05410652921e8001 AS builder
WORKDIR /src
# Standard library only, so the build needs no module downloads.
COPY go.mod ./
COPY app/ops/musicclips ./app/ops/musicclips
RUN CGO_ENABLED=0 go build -mod=mod -trimpath -ldflags="-s -w" -o /musicclips ./app/ops/musicclips

FROM ubuntu:26.04@sha256:c098726dd9b9733f3e885f8de0ef375206a311b0a317eadc40d347b1115fb944 AS tools
ARG YTDLP_VERSION=2026.12.12
ARG YTDLP_SHA256=64dc23fcd1838b1c085d20b4e60c63add7d8847f93348f58f28dc91ddf9a07cf
ARG DENO_VERSION=2.9.9
ARG DENO_SHA256_amd64=96d071a7efe3104f3aab665ea4cfd7be8268a9b0e1ecdb4648b0108da91dd909
ARG DENO_SHA256_arm64=038787cef2029b4c8260abfea17bbfd7b7af2d62e023d4d629d0006848c36df1
RUN apt-get update -y \
 && apt-get install -y --no-install-recommends ca-certificates curl unzip \
 && mkdir /tools \
 && curl -fsSL --retry 3 -o /tools/yt-dlp "https://github.com/yt-dlp/yt-dlp/releases/download/$YTDLP_VERSION/yt-dlp" \
 && echo "$YTDLP_SHA256  /tools/yt-dlp" | sha256sum -c - \
 && case "$(dpkg --print-architecture)" in \
      amd64) target=x86_64 sum=$DENO_SHA256_amd64 ;; \
      arm64) target=aarch64 sum=$DENO_SHA256_arm64 ;; \
      *) echo "no pinned deno for $(dpkg --print-architecture)" >&2; exit 1 ;; \
    esac \
 && curl -fsSL --retry 3 -o /tmp/deno.zip "https://github.com/denoland/deno/releases/download/v$DENO_VERSION/deno-$target-unknown-linux-gnu.zip" \
 && echo "$sum  /tmp/deno.zip" | sha256sum -c - \
 && unzip -q /tmp/deno.zip -d /tools \
 && chmod 0755 /tools/yt-dlp /tools/deno

FROM ubuntu:26.04@sha256:c098726dd9b9733f3e885f8de0ef375206a311b0a317eadc40d347b1115fb944
RUN apt-get update -y \
 && apt-get install -y --no-install-recommends ca-certificates ffmpeg python3 \
 && apt-get clean && rm -rf /var/lib/apt/lists/* \
 && useradd -u 65532 -M -s /usr/sbin/nologin nonroot \
 && install -d -o nonroot -g nonroot -m 700 /work
COPY --from=tools /tools/ /usr/local/bin/
COPY --from=builder /musicclips /app/musicclips
USER nonroot
# The caches of its helpers go where it may write.
ENV HOME=/work XDG_CACHE_HOME=/work/cache DENO_DIR=/work/cache/deno DENO_NO_UPDATE_CHECK=1
EXPOSE 9381
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["/app/musicclips", "healthcheck"]
ENTRYPOINT ["/app/musicclips"]
