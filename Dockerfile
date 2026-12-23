FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH TARGETVARIANT
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} go build -trimpath -ldflags='-s -w' -o /cpanel_exporter .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /cpanel_exporter /cpanel_exporter
EXPOSE 10083
ENTRYPOINT ["/cpanel_exporter"]
CMD ["--config.file=/etc/cpanel_exporter/cpanel_exporter.yml"]
LABEL org.opencontainers.image.title="cPanel exporter" \
      org.opencontainers.image.description="Prometheus exporter for cPanel hosting accounts: disk, files, bandwidth, mailboxes and SSL certificates" \
      org.opencontainers.image.vendor="ArabyHost" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.url="https://arabyhost.com/en/guides/monitor-cpanel-account/" \
      org.opencontainers.image.documentation="https://github.com/arabyhost/cpanel_exporter#readme" \
      org.opencontainers.image.source="https://github.com/arabyhost/cpanel_exporter" \
      io.artifacthub.package.readme-url="https://raw.githubusercontent.com/arabyhost/cpanel_exporter/main/README.md" \
      io.artifacthub.package.logo-url="https://arabyhost.com/icon-512.png" \
      io.artifacthub.package.category="monitoring-logging" \
      io.artifacthub.package.license="Apache-2.0" \
      io.artifacthub.package.keywords="cpanel,prometheus,exporter,hosting,ssl" \
      io.artifacthub.package.maintainers="[{\"name\":\"ArabyHost\",\"email\":\"support@arabyhost.com\"}]"
