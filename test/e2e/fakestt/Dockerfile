# fakestt: the speech engine for the end-to-end tests (test/e2e/fakestt).
# Standard library only, so the build needs no module downloads. The builder
# matches the main Dockerfile (go.mod toolchain).
FROM golang:1.27.5-trixie@sha256:523e75d7317f946a01ec5c2be132f9b54a7440a23c82cc1c05410652921e8001 AS builder
WORKDIR /src
COPY go.mod ./
COPY test/e2e/fakestt ./test/e2e/fakestt
RUN CGO_ENABLED=0 go build -mod=mod -trimpath -ldflags="-s -w" -o /fakestt ./test/e2e/fakestt

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=builder /fakestt /fakestt
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/fakestt"]
