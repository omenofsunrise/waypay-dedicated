FROM golang:1.26.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/server ./cmd/server
COPY internal ./internal
COPY sdk ./sdk
ARG VERSION=dev
RUN mkdir /extensions && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /server ./cmd/server

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /server /server
COPY web/dist/ /ui/
ENV DEDICATED_FRONTEND_DIR=/ui
COPY --from=build --chown=10001:10001 /extensions /extensions
USER 10001:10001
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=4s --start-period=30s --retries=6 CMD ["/server", "healthcheck"]
ENTRYPOINT ["/server"]
