FROM golang:1.25.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG SERVICE
RUN case "$SERVICE" in api|redirector|worker-otp|worker-bulk|worker-analytics) ;; *) exit 1 ;; esac && CGO_ENABLED=0 go build -trimpath -o /out/service "./cmd/$SERVICE"
FROM alpine:3.22
RUN apk add --no-cache ca-certificates && addgroup -S app && adduser -S -G app app
COPY --from=build /out/service /usr/local/bin/service
USER app
ENTRYPOINT ["/usr/local/bin/service"]
