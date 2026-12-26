# ROS 2 / DDS 接入插件（rosbridge WebSocket）

连接器使用真实 rosbridge v2 协议，经 `/rosapi/topics` 发现 ROS 2 主题，再发送 `subscribe` 接收 `publish` 消息。DDS 发现、消息类型与 QoS 由 ROS 环境中的官方 rosbridge 桥处理。每个主题对应一个 ThingsPanel 设备，并非自动识别一台完整机器人。

## 1. 在 ROS 2 主机启动官方桥

以 Ubuntu 24.04 / ROS 2 Jazzy 的已配置 ROS 软件源环境为例，以下命令由操作者执行；本次没有安装或操作外部设备。

```bash
sudo apt update
sudo apt install ros-jazzy-rosbridge-server
source /opt/ros/jazzy/setup.bash
# 使用自定义消息时，在启动桥之前 source 自己的工作空间：
# source /your/ros2_ws/install/setup.bash
# 设置为目标 ROS 网络实际使用的 ROS_DOMAIN_ID；以下仅为示例：
export ROS_DOMAIN_ID=0
ros2 launch rosbridge_server rosbridge_websocket_launch.xml address:=127.0.0.1 port:=9090
```

请使用 launch 文件，同时启动 WebSocket 和 rosapi。另一个已 source 同样环境的终端确认服务和消息：

```bash
ros2 service list
ros2 service call /rosapi/topics rosapi_msgs/srv/Topics '{}'
ros2 topic list -t
ros2 topic info /battery --verbose
# 记录本次安装的桥版本：
dpkg-query -W ros-jazzy-rosbridge-server ros-jazzy-rosapi
# 可选测试发布者（持续运行；用 Ctrl-C 停止）：
ros2 topic pub --rate 2 /battery sensor_msgs/msg/BatteryState '{voltage: 24.5, percentage: 0.8, present: true}'
```

`ROS_DOMAIN_ID`、DDS 网络和本机 ROS 消息包须与发布者匹配。远程连接时将 `address` 改为连接器可达的监听地址，配置相应 `ws://主机:9090`；跨不可信网络使用带认证的 TLS 反向代理及 `wss://`。`bearer_token` 只提供 HTTP 握手头，须由上游代理验证。TLS 使用系统 CA 验证，不跳过证书校验。容器中的 `127.0.0.1` 指容器自身，应改成桥的可达主机地址。

如需固定参考桥源码版本，可在已配置 ROS 2 Jazzy、git、rosdep、colcon 的独立工作空间构建：

```bash
mkdir -p ~/rosbridge_ws/src
cd ~/rosbridge_ws/src
git clone --branch 2.0.0 --depth 1 https://github.com/RobotWebTools/rosbridge_suite.git
cd ..
source /opt/ros/jazzy/setup.bash
rosdep install --from-paths src --ignore-src -r -y --rosdistro jazzy
colcon build --symlink-install
source install/setup.bash
ros2 launch rosbridge_server rosbridge_websocket_launch.xml address:=127.0.0.1 port:=9090
```

这套源码安装命令来自官方包结构与启动入口，本次未在 ROS 主机执行；ROS 发行版、系统依赖和固定桥版本的联合运行仍待验。[协议、官方源码和依赖许可](DEPENDENCIES.md)。

## 2. 构建和安装连接器

在本目录执行（独立 Go 模块）：

```bash
go mod download
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o ros2-connector .
# 在匹配的 Linux ARM64 主机运行，运行身份由安装器签发：
# 填写 .env.example 中的后端、MQTT、实例和运行令牌，导出为环境变量后：
./ros2-connector
```

也保留 `Dockerfile`、`device-connector.yaml` 和 `plugin-catalog-entry.example.json` 供现有安装器使用：

```bash
docker build -t ros2-connector:local .
docker run --rm --env-file .env -p 9001:9001 ros2-connector:local
```

`.env` 可由 `.env.example` 复制填写。清单中的 registry、image_id 和后端地址是占位示例，发布镜像后须替换；本次没有发布、部署或更改平台。SDK 负责接入点凭据、绑定、设备令牌和 MQTT 上报，插件接口保持 `Schema` / `Discover` / `Collect`。

## 3. 平台填写接入点

参考 [config.example.json](config.example.json)。`source_id` 由运行层表单加入，绑定后保持固定；`Discover` 与 `Collect` 接收同一份接入点配置，不传 `remote_id`。

| 字段 | 默认/要求 | 含义 |
| --- | --- | --- |
| `url` | 必填 | `ws://` 或 `wss://` rosbridge 地址 |
| `topics_service` | `/rosapi/topics` | 命名空间或重映射后的 rosapi Topics 服务 |
| `topics` | `[]`，全部主题 | 精确的绝对主题名白名单，配置了但图中不存在的主题会报错 |
| `sample_ms` | 1500，10–10000 | 完成订阅后读取消息的窗口；取每个主题最后一条消息 |
| `timeout_ms` | 6000，100–60000 | 连接、发现、订阅和读取的总时间上限 |
| `max_topics` | 64，1–256 | 筛选后主题上限，超过报错，不静默截断 |
| `max_message_bytes` | 4194304，1024–16777216 | 每个 WebSocket 消息大小上限 |
| `bearer_token` | 可选 | 反向代理鉴权头；不写入遥测 |

内置运行层每 10 秒采集一次，单次调用还受到运行层 15 秒上限约束；请让总超时大于正常发现耗时加采样窗口，并小于运行层上限。大量主题时请用白名单。若仅运行上面的 `/battery` 测试发布者，白名单应只写 `["/battery"]`，示例中的 `/odom` 也须存在才会成功。

主题绝对名本身是稳定 `Device.ID`，例如 `/battery`；平台运行层以接入点 `source_id` 加远端 ID 生成设备编号，隔离不同来源。主题改名会成为新设备，类型变化应重新核对物模型。发现结果按主题名排序。

采集返回示例：

```json
{
  "/battery": {
    "ros_topic": "/battery",
    "ros_type": "sensor_msgs/msg/BatteryState",
    "received_at": "2026-12-26T03:00:00Z",
    "msg.voltage": 24.5,
    "msg.present": true,
    "msg.header.frame_id": "base_link",
    "msg.cell_voltage": "[4.1,4.2]"
  }
}
```

对象展平为 `msg.` 前缀的点分字段；数组保留为 JSON 字符串；空值省略；整数在驱动和序列化环节保持原始十进制精度，但平台及前端对大整数的存储精度需另验。`received_at` 是连接器收到消息的 UTC 时间，消息自带时间仍留在 `msg.header.stamp.*`。

每次采集建立新连接、查询当前图、订阅主题，结束时关闭连接，由桥清理订阅。未收到数据的主题省略；有部分主题收到数据时返回这部分；全部静默则报错，不生成零值或沿用上一轮缓存。总超时、取消、服务失败、错误状态、断线、非法消息均返回错误，运行层跳过该次上报。空 ROS 图返回空结果。

## 4. 离线可复现样本

[testdata/rosbridge.json](testdata/rosbridge.json) 是人工构造的 rosbridge 协议样本，含 BatteryState 和 Odometry，**不是实机抓包**。测试启动本机真实 WebSocket 服务，并调用实际 `Discover` / `Collect`，覆盖正常、错误及取消链路：

```bash
GOMAXPROCS=2 go test -p 2 ./...
# 单独启动可交互的离线上游（终端 A；无 ROS/DDS，Ctrl-C 停止）：
go run ./cmd/rosbridge-fixture -listen 127.0.0.1:9090 -sample testdata/rosbridge.json
# 终端 B 可以运行连接器，平台接入点填 ws://127.0.0.1:9090
```

预先缓存 Go 模块后，`GOPROXY=off GOSUMDB=off GOMAXPROCS=2 go test -p 2 ./...` 可全程离线复现；没有缓存的首次运行需要下载依赖。离线程序仅用于协议验证，没有 DDS、rosapi 实现或机器人行为，不能代替实机验收。

## 范围与待验

- 已实现：ROS 2 rosbridge v2 文本 JSON 主题发现及只读订阅、类型保留、筛选、稳定 ID、有限采样、超时取消、大小与主题数量限制。
- 不包含：原生 DDS/RTPS 直接接入、机器人级自动归组、ROS 参数、任意服务调用、发布控制命令、Actions、连续无损录制、CBOR/PNG/应用层分片、图像流专门处理。
- QoS 由桥版本及其现有订阅决定，本插件不假设所有传感器 QoS 都兼容。低频或瞬时主题可能落在采样窗口外；transient-local 桥可能重发历史消息，`received_at` 不表示传感器新鲜度。请按消息自带时间判断时效。
- 待验：目标 ROS 2 发行版、DDS 网络、实机桥版本、自定义消息、QoS、TLS 代理、真实 ThingsPanel 绑定和遥测展示、长时间多主题负载。

## 本地真实平台联调

总控联调使用 `cmd/labsim`，默认监听 `0.0.0.0:9090`，接入点配置与确定值见 [live/case.json](live/case.json)，构建、网络别名、边界和校验方法见 [live/NOTES.md](live/NOTES.md)。`live/READY` 表示本插件已提交总控队列，平台全流程结果以总控写回的 `live/平台验收.json` 为准。
