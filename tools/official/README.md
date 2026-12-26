# Linux 设备接入插件

48 个独立 Go 模块的入口位于 connectors/<id>/。发行版按架构分开构建，镜像归档中仅包含默认构建的应用、运行依赖和许可材料，不使用 fleetlab 构建标签。嵌入的独立外置网关需按插件说明在设备侧部署。FOCAS 的厂商库由使用者自行取得并部署到网关。测试数据与演示令牌仅供隔离网络内的独立模拟器，不能用于实际部署。

在仓库根目录使用 Go 1.26.2、Docker、Python 3.12。先为 DLMS 测试在独立 Python 环境安装 connectors/dlms/bridge/requirements.txt 并设置 DLMS_TEST_PYTHON。各命令均应成功后再继续。

```sh
python3 tools/official/build.py
python3 tools/official/licenses.py
docker run --rm --network none alpine:3.21 cat /etc/ssl/certs/ca-certificates.crt > dist/official/ca.pem
bash tools/official/runtime.sh
python3 tools/official/pack.py
```

build.py 对两个架构编译，并在主机执行测试。各步骤均可在独立工作区执行。licenses.py 收集模块许可文本。runtime.sh 构建 OMS 和 DLMS 的外部解码运行环境，DLMS 归档保留桥接源码、许可证与 Gurux 对应源码。pack.py 生成 OCI 和 docker load 兼容的归档。构建目录的示例 entry 用于描述插件能力，不能直接发布。发行时由 ThingsPanel 安装器工作流锁定本仓库提交、两个架构的实际镜像与归档摘要，按镜像存储类型签发安装目录。用户通过平台资源中心安装，无需手工导入示例 entry。

EEBUS 运行身份必须在各自环境生成，私钥不随源码、模拟器或发行镜像提供。其他协议的发现范围、网关限制与许可详见各自 README 和第三方许可说明。
