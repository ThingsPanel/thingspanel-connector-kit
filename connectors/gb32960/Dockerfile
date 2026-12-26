FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /gb32960-bridge ./cmd/gb32960-bridge
RUN mkdir /spool
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /app /app
COPY --from=build /gb32960-bridge /gb32960-bridge
COPY --from=build --chown=10001:10001 /spool /var/lib/gb32960
USER 10001:10001
EXPOSE 9001
ENTRYPOINT ["/app"]
