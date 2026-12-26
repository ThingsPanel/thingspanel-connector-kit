# 远端只读 BLE 网关

正式插件支持本机 BlueZ 和显式配置的远端网关。远端模式填写 `bridge_url`、`bridge_token` 和 `bridge_timeout_ms`（默认 5000，100–30000 毫秒）。地址留空使用本机 BlueZ。远端网关返回原始 GATT 字节，插件按 characteristics 配置解码和换算。此版本将前期未交付的 `values` 草案改为 `raw` 协议，客户端与网关必须一起更新。

在有蓝牙设备权限的 Linux 网关上构建并启动独立服务

```sh
GOMAXPROCS=2 CGO_ENABLED=0 go build -o ble-bridge ./cmd/ble-bridge
# BLE_BRIDGE_TOKEN 由部署环境注入私有令牌，无默认密钥
./ble-bridge -listen 0.0.0.0:8443 -tls-cert /etc/ble/cert.pem -tls-key /etc/ble/key.pem
```

网关需要 BlueZ bluetoothd、系统 D-Bus 和适配器访问权限。可执行文件默认监听 127.0.0.1:8080，令牌为空拒绝启动。跨主机使用 TLS 或受保护网络，插件验证系统信任的 TLS 证书。远端服务只允许发现和读取，不执行命令。扫描请求串行处理，GATT 连接后等待 ServicesResolved，再按 UUID 调用 ReadValue。需要配对的设备请在网关上预先完成配对，当前没有远程配对或写入能力。

协议固定为两个 POST 路径，请求带 `Content-Type: application/json` 和 `Authorization: Bearer <token>`。

- `/v1/discover` 请求 `{"adapter":"hci0","scan_ms":1000}`，响应 `{"devices":[{"ID":"设备蓝牙地址","Name":"设备名称","Description":"说明"}]}`。
- `/v1/read` 请求 `{"address":"设备蓝牙地址","uuids":["完整特征UUID"]}`，响应 `{"raw":{"完整特征UUID":"base64编码的特征原始字节"}}`。插件对每个字段调用本地 decodeValue，不从桥接端接收遥测字段值。
- 未授权为 401，参数非法为 400，未知路径为 404，BlueZ 错误为 502。请求最大 64 KiB，最多 64 个 UUID，单次操作上下文最长 25 秒。插件超时和调用方上下文也可提前取消请求。响应大小限制 1 MiB，禁止 HTTP 重定向。

独立模拟器是 `live/sim.py`，仅 Python3 标准库，默认监听 0.0.0.0:8080。按 `live/case.json` 使用主机名 sim-ble-gatt。模拟端只提供原始特征字节 2e09，可设置 BLE_BRIDGE_TOKEN 验证鉴权，BLE_SIM_PORT 更换独立测试端口。

```sh
python3 live/sim.py
GOMAXPROCS=2 go test -p 1 .
```

测试会自行启动独立 Python 进程使用随机端口并清理，验证默认构建的三轮发现和采集。真实网关的蓝牙访问仍需目标 Linux 硬件验收。

新增网关使用 Go 标准库和既有 godbus/dbus/v5 v5.2.2（BSD-2-Clause），无新增第三方依赖。BlueZ 官方接口资料见 [Adapter API](https://bluez.readthedocs.io/en/latest/adapter-api/) 和 [GATT API](https://bluez.readthedocs.io/en/latest/gatt-api/)。
