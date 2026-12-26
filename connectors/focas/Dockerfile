FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app .
# Mount a same-architecture licensed FOCAS bridge + shared libraries at /opt/focas.
# base (rather than static) supplies glibc for the external C bridge.
FROM gcr.io/distroless/base-debian12:nonroot
COPY --from=build /app /app
ENV FOCAS_BRIDGE_PATH=/opt/focas/focas-read
ENV LD_LIBRARY_PATH=/opt/focas/lib
USER 10001:10001
EXPOSE 9001
ENTRYPOINT ["/app"]
