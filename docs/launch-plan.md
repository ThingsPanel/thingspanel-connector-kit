# 首发与文档迁移

## 官网开发入口

官网仓库 `ThingsPanel/thingspanel.github.io` 的 `source` 分支提供英文原文和简体中文翻译。主入口为 [connector-sdk](https://docs.thingspanel.cn/zh-Hans/docs/developer-guide/developing-plug-in/connector-sdk)。[customProtocol](https://docs.thingspanel.cn/zh-Hans/docs/developer-guide/developing-plug-in/customProtocol) 保留迁移说明，链接固定历史版本的旧接口文档。首发上传压缩包后，在两种语言的主指南添加同一固定版本下载链接。

## 旧 SDK 和模板

新项目使用 `device-connector-sdk-go v1.1.0`。旧 SDK 和 `protocol-plugin-template` 的存量用户沿用现有版本，按迁移说明核对运行身份、设备配置、回调和遥测格式，再决定迁移。模板来源、参照文件及许可记录在各模板 README。

## 首发顺序

1. 按[自动安装与资源中心发布](publish-and-install.md)生成并验证签名目录、发布镜像，准备资源中心条目。
2. 在隔离目标平台用超管验证安装与插件健康，并以租户身份验证配置、绑定和遥测读回。
3. 将两套模板的验收结果写入发布说明，按同一版本打包 Skill、模板和指南。资源中心条目通过审核后，验证安装按钮与插件 ID，补齐官网固定版本链接。
