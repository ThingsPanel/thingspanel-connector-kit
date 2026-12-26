# IgH 远程只读桥接

在已有 IgH Master、可用网卡和从站的 Linux 网关上运行。Python 3.12 标准库即可，不需 pip 依赖。桥接进程用户必须能够执行指定 CLI 并访问相应 /dev/EtherCATN。

```sh
# 令牌由部署环境安全注入，不能为空，无默认令牌。
export ETHERCAT_GATEWAY_TOKEN='替换为现场独立令牌'
python3 bridge/igh_gateway.py --host 0.0.0.0 --port 8098 --ethercat-bin /usr/bin/ethercat --timeout 5
```

正式插件接入点显式配置 gateway_url 和 gateway_token。未配置 gateway_url 时保留本机 IgH CLI 模式，CLI 路径由 TP_ETHERCAT_BIN 环境变量控制。timeout_ms 是插件每次读取的截止时间，网关 --timeout 是 CLI 执行上限，两者应按现场响应时间协调。

公网或不可信网络使用 HTTPS 反向代理保护 Bearer 令牌和返回值，网关服务绑定内网或代理回环地址。插件验证系统信任的 TLS 证书，禁止携带鉴权信息的重定向，不接受地址里的查询参数或用户信息。

协议固定为 POST /v1/ethercat/read，Authorization 头为 Bearer 加部署令牌。请求只允许如下两种 JSON 对象。

```json
{"command":"slaves","master":0}
```

```json
{"command":"upload","master":0,"position":1,"type":"uint16","index":"0x2000","subindex":"0x01"}
```

成功返回 {"output":"IgH CLI 标准输出原文"}。插件复用现有 CLI 文本解析、位置 ID 和 scale 换算。失败返回非 2xx 和 {"error":"错误说明"}。非法参数 400、令牌错误 401、主站繁忙 503、CLI 不可用或读取失败 502。

桥接端固定构造 slaves 或 upload 命令参数，检查所有字段、数值范围和数据类型，禁止额外字段。请求不能指定可执行文件或 shell 片段，调用 subprocess.run 时不启用 shell。网关串行执行 SDO 读取。它不会启动或改变主站状态，SDO 读取对象仍需由现场设备文档确认。

默认正式二进制不包含 fleetlab 返回值或实验令牌。live/sim.py 是单独实验服务，提供同一协议的固定响应，用于无硬件联调。
