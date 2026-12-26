# 远程 FOCAS 只读网关 v1

网关可部署在有合法厂家库、能够连接 CNC 的 Windows 或 Linux 主机。生产实现为本目录 `server.py`，只使用 Python 3 标准库，并启动原有 `focas_read.c` 编译出的真实厂家库驱动。每个网关固定对应一台 CNC 和一个路径。客户端请求不能指定可执行文件、命令、机床地址或厂家函数。

## 部署

先按插件主 README 编译原 C 桥并安装客户的匹配厂家运行库。随后为网关配置环境变量。

```sh
export FOCAS_BRIDGE_PATH=/opt/focas/focas-read
export FOCAS_CNC_HOST=192.0.2.10
export FOCAS_CNC_PORT=8193
export FOCAS_CNC_PATH=1
export FOCAS_CNC_TIMEOUT=1
# FOCAS_GATEWAY_TOKEN 由运维注入，必须与客户端 bridge_token 一致。
python3 bridge/server.py --listen 0.0.0.0 --port 8443 --cert /run/tls/server.crt --key /run/tls/server.key
```

Windows 可在 PowerShell 中设置相同名称的 `$env:` 变量，`FOCAS_BRIDGE_PATH` 指向绝对路径的 `focas-read.exe`。网关必须具备厂家库运行环境。令牌缺失或桥文件不可执行时拒绝启动，没有默认测试令牌。默认监听 `127.0.0.1:8080`。可在本机反向代理后提供 TLS，或由网关 `--cert/--key` 直接提供 TLS。客户端使用系统 CA 验证服务器证书。证书名称需要匹配网关地址。

生产客户端接入点增加以下配置。

```json
{
  "host": "192.0.2.10",
  "port": 8193,
  "path": 1,
  "timeout_seconds": 1,
  "source_id": "workshop-a-machine-01",
  "bridge_url": "https://cnc-gateway.example:8443",
  "bridge_token": "<由运维注入的网关令牌>",
  "bridge_timeout_seconds": 3
}
```

`host/port/path` 延续原设备标识算法。远程模式下机床的实际连接参数由网关管理员固定，客户端 `host/port` 用于维持该机床的绑定身份，应与部署记录一致。`path` 必须与网关配置相同。桥地址、令牌和超时不进入设备 ID。留空 `bridge_url` 时继续调用本地厂家 C 桥。

`bridge_allow_http=true` 允许在明确可信的隔离网络使用 HTTP，默认关闭。客户端不跟随重定向，避免令牌被转发。`bridge_timeout_seconds` 为整次远程请求时限，范围 1–14 秒，默认 3 秒，并遵守调用者更短的 context。网关执行 C 桥的总时限为 14 秒。

## 固定只读协议

`POST /v1/read`，`Content-Type: application/json`，`Authorization: Bearer <token>`。

```json
{"operation":"collect","path":1}
```

只接受 `operation=discover|collect` 和整数 `path`，请求大小上限 2048 字节，拒绝额外字段。每次请求执行预配置驱动的同名操作，该驱动调用厂家 FOCAS API。没有运行命令、任意函数调用或修改 CNC 的接口。

成功返回 HTTP 200 和原 C 桥的 `focas-read/1` 快照。Discover 包含系统信息，Collect 还包含全部状态及速度/进给原始数据。示例响应见插件 `testdata/collect.json`。插件统一复用既有快照解析和完整性校验，接收上限 64 KiB。错误返回 400、401、404 或 502，错误正文不包含令牌、厂家参数或子进程 stderr。客户端只报告 HTTP 状态。

## 边界

远程网关不消除 FANUC 厂家授权要求，仍需客户合法库和匹配 OS/架构。没有复制或分发厂家头文件、DLL、SO。Go 插件无 CGO，可部署在与厂家库主机不同的架构。生产网关只含真实 C 驱动调用，没有样本、模拟值或测试密钥。独立模拟器位于 `live/sim.py`，不依赖生产网关启动。
