FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG APP=connector
RUN if [ "$APP" = "mock-service" ]; then go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/mock-service; else go build -trimpath -ldflags="-s -w" -o /out/app .; fi

FROM alpine:3.20
RUN apk add --no-cache ca-certificates && adduser -D -H -u 10001 app
COPY --from=build /out/app /app
USER 10001
EXPOSE 9001 8080
ENTRYPOINT ["/app"]
