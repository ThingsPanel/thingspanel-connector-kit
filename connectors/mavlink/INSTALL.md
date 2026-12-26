# 安装与启动

本目录是独立 Go module。最低 Go 1.25（由锁定的 gomavlib v3.3.5 要求）；现有 Dockerfile 使用 Go 1.26，并构建不依赖 CGO 的二进制。驱动沿用已有 SDK 的回调与绑定契约。

## 本机构建

```sh
go mod download
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -o mavlink-connector .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o mavlink-connector-linux-arm64 .
```

SDK 服务启动示例，地址与令牌使用实际平台配置：

```sh
export CONNECTOR_SERVICE_IDENTIFIER=mavlink
export CONNECTOR_INSTANCE_ID=mavlink-1
export CONNECTOR_LISTEN_ADDR=:9001
export THINGSPANEL_BACKEND_URL=http://127.0.0.1:9999
export TP_MQTT_BROKER=tcp://127.0.0.1:1883
export TP_PLUGIN_RUNTIME_TOKEN_FILE=/run/secrets/plugin-runtime-token
./mavlink-connector
```

运行身份令牌由 ThingsPanel 管理环境注入，不能把占位符作为生产令牌。HTTP 健康检查为 `http://127.0.0.1:9001/health`。从平台创建服务接入点后按 README 填协议配置、发现并绑定设备，绑定记录及上报使用已有 runtime。

## 容器材料

```sh
docker build -t mavlink-connector:1.0.0 .
```

已有 `device-connector.yaml` 与 `plugin-catalog-entry.example.json` 保留作为平台安装材料；其中 `registry.example.com` 和全零镜像摘要是占位值，须替换为实际构建镜像及其摘要后再导入。不要把占位摘要当成已发布镜像。

UDP 接入需要额外映射与 `address` 一致的 UDP 端口，例 `-p 14550:14550/udp`，容器内配置 `0.0.0.0:14550`；SDK 回调另外映射 `9001/tcp`。TCP 模式只需容器能访问上游目标地址。容器中的 `127.0.0.1` 指容器自身，不是宿主机。MAVLink 网络端口不与 HTTP 健康检查端口混用。

本次只完成源码构建检查，未执行镜像构建、推送、安装或部署。使用的生产基础镜像、平台运行身份与真实网络连通性需在安装环境验收。
