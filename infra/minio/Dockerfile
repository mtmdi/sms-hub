FROM golang:1.25.5-alpine AS build
RUN apk add --no-cache ca-certificates git
ENV CGO_ENABLED=0 GOBIN=/out GOTOOLCHAIN=local
RUN go install github.com/minio/minio@9e49d5e7a648f00e26f2246f4dc28e6b07f8c84a
RUN go install github.com/minio/mc@7394ce0dd2a80935aded936b09fa12cbb3cb8096
FROM alpine:3.22
RUN apk add --no-cache ca-certificates curl && addgroup -S -g 10001 storage \
    && adduser -S -D -u 10001 -G storage storage && mkdir /data && chown storage:storage /data
COPY --from=build /out/minio /out/mc /usr/local/bin/
USER storage
ENTRYPOINT ["minio"]
