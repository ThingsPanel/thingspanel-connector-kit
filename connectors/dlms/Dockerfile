FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app .
FROM python:3.12-slim-bookworm
WORKDIR /opt/dlms
COPY bridge/requirements.txt ./bridge/requirements.txt
RUN python -m pip --disable-pip-version-check --no-cache-dir install --require-hashes -r bridge/requirements.txt \
    && mkdir -p /opt/dlms/upstream-source \
    && python -m pip --disable-pip-version-check --no-cache-dir download --no-deps --no-binary=:all: \
       --require-hashes -r bridge/requirements.txt -d /opt/dlms/upstream-source
COPY bridge/ ./bridge/
COPY README.md THIRD_PARTY_NOTICES.md ./
COPY --from=build /app /app
ENV DLMS_PYTHON=/usr/local/bin/python3
USER 10001:10001
EXPOSE 9001
ENTRYPOINT ["/app"]
