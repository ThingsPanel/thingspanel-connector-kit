# 自动安装与资源中心发布

## 准备制品

1. 给插件分配稳定 ID。模板的 `metadata.name`、`metadata.connectorKey`、`spec.mqttTopicPrefix`、签名目录条目 ID、运行时服务标识及资源中心安装目标都使用同一 ID。更新版本、镜像、HTTP 端口和健康路径。项目使用 HA 发布源码的 [安装清单结构](https://github.com/ThingsPanel/thingspanel-device-connector-homeassistant/blob/0b3240e060def50e124495f478a79ea9d1809ab0/device-connector.yaml)。
2. 按目标平台的 CPU 架构构建并推送镜像。记录源码提交、版本、架构和镜像摘要。将下面的镜像地址换成平台可拉取的仓库地址。

   ```sh
   image=registry.example.com/connectors/my-connector:1.0.0
   docker buildx build --platform linux/amd64,linux/arm64 --tag "$image" --push .
   docker buildx imagetools inspect "$image"
   ```

3. 把镜像引用及摘要、清单、版本说明、部署网络要求和验证记录提交给目标平台安装目录的维护方。模板中的 `device-connector.yaml` 描述应用，运行时安装以目标 Agent 已验证的签名目录为准。由目录维护方在现有发布链路中加入条目、签名和分发，并核对 Agent 返回的 ID、版本、HTTP 健康检查与服务注册项。本包没有该目录的签名材料和写入入口。
4. 确认目标环境注入实例 ID、服务标识、后端地址、托管运行凭据和 MQTT broker。TCP 设备还需可达的协议端口，三方模板需能访问租户配置的服务地址。租户第三方凭据由安装后的接入点保存。

## 生成并验证签名目录

两套模板均附 `plugin-catalog-entry.example.json`。将占位 `image_id` 换成目标架构镜像实际的 `docker image inspect --format '{{.Id}}' IMAGE` 输出，按目标环境填写后端和 MQTT 地址。OCI 仓库摘要用于锁定分发，Agent 使用本机镜像 ID。先将相应镜像拉取或导入安装主机。HA 的现有离线分发链路按架构分发镜像归档，并校验归档 SHA-256。

在安装器仓库中使用 `tools/plugin_catalog.py` 签发整份目录，纳入该环境现有条目。先在独立目录验证，再将 `plugin-catalog.json` 和同名 `.sig` 交给安装器的受信分发链路。

```sh
python3 tools/plugin_catalog.py publish --key "$CATALOG_SIGNING_KEY" \
  --out "$STAGING_DIR" --version "$CATALOG_VERSION" \
  --plugin-file "$EXISTING_ENTRY" --plugin-file "$NEW_ENTRY"
python3 tools/plugin_catalog.py verify --trust-root "$AGENT_TRUST_ROOT" \
  --catalog "$STAGING_DIR/plugin-catalog.json"
```

HA 的架构包流程以 HA 条目为前提，其他插件沿用签名目录格式，由安装器维护方确认分发入口。现有 Agent 创建容器时不映射宿主机端口。协议模板的 TCP 9002 需由部署方提供受控设备网络，隔离验证可将模拟器与插件放入同一网络。

## 提交资源中心条目

以 [线上 HA 条目](https://r.thingspanel.cn/marketplace/plugins/homeassistant) 为参考，向资源中心维护方提交插件 ID、插件名称、简介、图标、适用平台与架构、版本、文档链接、安装及租户配置说明。HA 当前页面由资源中心前端提供专用路由，安装按钮使用 `/redirect/_change`，其 `redirect` 参数为 `apply/plugin?tab=install&plugin=homeassistant`。平台传入 `platform_origin` 时沿用该地址，直接打开资源中心时由用户选择平台。

线上统一跳转当前对带查询参数的安装目标只显式接受 HA。新插件需要资源中心维护方加入对应的详情页和允许的安装目标，并与目标平台安装页联调；只替换链接中的 ID 无法发布新条目。可见入口未提供通用设备接入插件自助提交流程，提交入口、审核人与上架时间由资源中心维护方确认。

## 在隔离平台验收

| 验收项 | 通过条件 |
| --- | --- |
| 目录与链接 | Agent 提供正确的插件 ID 和版本。资源中心按钮到达目标平台的插件安装页并选中同一 ID |
| 安装 | 超级管理员在「应用管理 → 插件管理 → 插件安装」提交。状态进入运行，镜像版本、健康路径和托管身份调用均可核对 |
| 协议模板 | 创建使用该协议的设备模板和设备，模拟器使用平台绑定的设备编号发送报文，设备详情读回温湿度与序号 |
| 三方模板 | 租户保存本租户接入点，发现并绑定模拟服务设备。验证新增和解绑触发对账，设备详情读回指标与观测时间 |
| 下行 | 插件支持下行时，记录命令回执、实际动作和设备后续状态 |
| 首发资源包 | 同一版本归档 README、Skill、两套完整 Go 模板和发布指南。解压后分别执行模板 README 的联调步骤 |

## 归档 Connector Kit

从仓库根目录打包，版本与后续发布标签一致。将压缩包和 SHA-256 随发布说明上传，并用实际资产 URL 更新官网指南。

```sh
version=v0.1.0
archive="thingspanel-connector-kit-${version}.tar.gz"
COPYFILE_DISABLE=1 tar --exclude=.DS_Store -czf "$archive" README.md README.zh-CN.md docs skills templates
shasum -a 256 "$archive" > "$archive.sha256"
```
