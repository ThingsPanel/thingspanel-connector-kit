FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app .
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /app /app
COPY --from=build /src/licenses /licenses
COPY --from=build /src/THIRD_PARTY.md /THIRD_PARTY.md
USER 10001:10001
EXPOSE 9001
ENTRYPOINT ["/app"]
