# fakecodes: the login code sender for the end-to-end tests (test/e2e/fakecodes).
# Standard library only, so the build needs no module downloads. The builder
# matches the main Dockerfile (go.mod toolchain).
FROM golang:1.27.5-trixie@sha256:523e75d7317f946a01ec5c2be132f9b54a7440a23c82cc1c05410652921e8001 AS builder
WORKDIR /src
COPY go.mod ./
COPY test/e2e/fakecodes ./test/e2e/fakecodes
RUN CGO_ENABLED=0 go build -mod=mod -trimpath -ldflags="-s -w" -o /fakecodes ./test/e2e/fakecodes

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=builder /fakecodes /fakecodes
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/fakecodes"]
