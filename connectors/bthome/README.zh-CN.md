# ThingsPanel BTHome v2 连接器

本插件由 Linux BlueZ 接收器读取附近 BLE 广播，并把未加密的 BTHome v2 服务数据映射成设备遥测。它不连接传感器、不配对设备，也不通过模拟器或通用 JSON 接口取数。

## 运行要求

- Linux 主机运行 BlueZ `bluetoothd`，且至少有一个可用 BLE 适配器，例如 `hci0`。
- 插件进程可访问系统 D-Bus，D-Bus 策略允许调用 `org.bluez.Adapter1` 并读取 BlueZ ObjectManager。
- 使用 Docker 时，需要把主机的 `/run/dbus/system_bus_socket` 挂入容器。适配器和扫描由主机的 BlueZ 服务管理。
- SDK 按 ThingsPanel 服务访问生命周期管理绑定和上报。接入点配置可设 `adapter`（默认 `hci0`）和 `scan_seconds`（默认 5，范围 1–30）。运行时会加入 `source_id`，驱动不把它当远端设备 ID。

## 本地运行

```sh
cd connectors/bthome
go mod download
CONNECTOR_SERVICE_IDENTIFIER=bthome \
CONNECTOR_INSTANCE_ID=bthome-local \
go run .
```

这需要 ThingsPanel SDK 所需的其余环境变量和可访问的本机 BlueZ D-Bus。没有 Linux BlueZ 的环境可运行离线测试，但无法进行真实无线扫描。

## Docker 部署示例

先在 Linux 主机启动 BlueZ，再让容器访问系统总线。以下示例只展示硬件接收通道，ThingsPanel 环境变量仍需按部署环境传入：

```sh
sudo systemctl enable --now bluetooth
docker build -t thingspanel-bthome:local .
docker run --rm --network host \
  -v /run/dbus/system_bus_socket:/run/dbus/system_bus_socket \
  -e CONNECTOR_SERVICE_IDENTIFIER=bthome \
  -e CONNECTOR_INSTANCE_ID=bthome-local \
  thingspanel-bthome:local
```

若 BlueZ D-Bus 策略不允许容器用户调用发现方法，需由主机管理员为该运行身份配置最小 D-Bus 权限。此连接器不建议通过挂载额外设备节点绕过 BlueZ。

## 设备编号与数据

发现 ID 使用 BlueZ 广播设备地址（大写 MAC 格式），每次扫描保持一致。SDK 将其作为 `remote_id` 绑定，采集结果以相同 ID 为键。设备名称优先用广播名称，缺失时使用地址生成名称。

当前解码器涵盖常见数值测量、布尔传感器、文本、原始字节及官方对象表中的若干对象，完整支持清单见 `driver.go` 的 `objectSpecs`。多个同名值按广播顺序产生 `_2`、`_3` 后缀。已知但尚未实现的对象和未知对象会明确报错，不会静默返回不完整读数。加密广播暂不支持，因为需要每台设备的 16 字节密钥及 BTHome AES-CCM nonce/counter 处理。事件对象（按钮、命令、调光器）不在本驱动当前支持范围。

离线协议样本来自 BTHome 格式文档示例 `D2FC 40 02C409 03BF13`。BlueZ 的 ServiceData 属性去掉 16 位 UUID 后，驱动输入为 `40 02 C4 09 03 BF 13`，期望输出温度 `25`、湿度 `50.55`。自动化测试会调用上游 `Discover` 与 `Collect` 函数，并验证拒绝加密、错误版本、未知对象、截断对象和非法布尔值。

## 参考与依赖

- [BTHome v2 格式和对象表](https://bthome.io/format/)
- [BTHome 加密说明](https://bthome.io/encryption/)
- [BlueZ Adapter API](https://kernel.googlesource.com/pub/scm/bluetooth/bluez/+/master/doc/adapter-api.txt)
- [BlueZ Device API](https://kernel.googlesource.com/pub/scm/bluetooth/bluez/+/master/doc/device-api.txt)
- D-Bus Go 绑定 `github.com/godbus/dbus/v5 v5.1.0`，BSD-2-Clause。
- MQTT 客户端 `github.com/eclipse/paho.mqtt.golang v1.5.0`，EPL-2.0 / EDL-1.0。
- ThingsPanel 连接器 SDK `github.com/thingspanel/device-connector-sdk-go v1.1.0`，其许可按该上游仓库发布文件为准。

协议 UUID `0xFCD2` 的使用遵循 BTHome 站点公布的授权声明。协议文档和此 UUID 授权不等于对任意广播设备、加密密钥或设备厂商扩展的兼容承诺。

## 验证

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```
