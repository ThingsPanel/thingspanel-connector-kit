FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app .
FROM debian:trixie-slim
RUN echo 'deb http://deb.debian.org/debian trixie-backports main' > /etc/apt/sources.list.d/backports.list \
    && apt-get update && apt-get install -y --no-install-recommends -t trixie-backports wmbusmeters ca-certificates \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /app /app
USER 10001:10001
EXPOSE 9001
ENTRYPOINT ["/app"]
