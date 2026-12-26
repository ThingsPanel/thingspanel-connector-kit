FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app .
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /app /app
COPY THIRD_PARTY.md /licenses/THIRD_PARTY.md
COPY licenses /licenses
COPY internal/tahu/LICENSE internal/tahu/UPSTREAM /licenses/tahu/
USER 10001:10001
EXPOSE 9001
ENTRYPOINT ["/app"]
