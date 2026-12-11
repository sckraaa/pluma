# fakecdn: the Gcore CDN resource of the HTTPS CDN for the end-to-end tests
# (test/e2e/fakecdn). Standard library only, so the build needs no module
# downloads. The builder matches the main Dockerfile (go.mod toolchain).
FROM golang:1.27.5-trixie@sha256:523e75d7317f946a01ec5c2be132f9b54a7440a23c82cc1c05410652921e8001 AS builder
WORKDIR /src
COPY go.mod ./
COPY test/e2e/fakecdn ./test/e2e/fakecdn
RUN CGO_ENABLED=0 go build -mod=mod -trimpath -ldflags="-s -w" -o /fakecdn ./test/e2e/fakecdn

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=builder /fakecdn /fakecdn
USER nonroot
# 8080: the CDN, for the clients of the stand; 8081: the control API, for
# the tests only.
EXPOSE 8080 8081
ENTRYPOINT ["/fakecdn"]
