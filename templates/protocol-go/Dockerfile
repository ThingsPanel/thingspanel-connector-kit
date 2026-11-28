FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/protocol-go . && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/device-simulator ./cmd/device-simulator

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=build /out/protocol-go /usr/local/bin/protocol-go
EXPOSE 9001 9002
ENTRYPOINT ["/usr/local/bin/protocol-go"]
