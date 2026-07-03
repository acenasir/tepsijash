FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tepsijashd ./cmd/tepsijashd

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && adduser -D -H tepsi
COPY --from=build /tepsijashd /usr/local/bin/tepsijashd
# Runs as root by default because the local-node mode needs the Docker
# socket; drop to the tepsi user (and use a tcp:// node) for a hardened
# split deployment.
VOLUME /var/lib/tepsijash
ENV TEPSI_DB=/var/lib/tepsijash/tepsijash.db
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/tepsijashd"]
