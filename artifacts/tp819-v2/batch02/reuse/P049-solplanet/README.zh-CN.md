# P049 Solplanet AI-Dongle LAN：复用 P001
TP-819-v2 免费任务。固定来源 evcc 指定修订中的本地 HTTP GET 即可完全表达为 ThingsPanel P001 通用主动 HTTP poll 配置，不创建独立仓库，不添加插件代码或改变 P001 1.0.0 的已发布镜像。实测 P001 精确提交 cb80cab0f874824e4af2f2d309614c023914072f。

- grid: device=3, /pac → grid_power_w
- pv: device=4, /ppv → pv_power_w
- battery: device=4, /pb → battery_power_w, /soc → battery_soc_pct
- pv-battery: device=4, /ppv、/pb、/soc 三项合并，避免重复调用同 endpoint；如果现场 firmware 响应没有全部字段，选择实际已确认的单项 profile。不要同时绑定 combined 和 component profiles。
保留来源正负号、零值及单位 W / %；并不推断电网进出口/电池充放电方向，现场比较电表和设备状态确认。P001 校验数值语法及必填缺失/null，不校验 SOC 物理范围，不把异常 flag（源未定义语义）自行当成功字段。未映射累计能量/相电流/设备时间，不添加电池控制、充电模式或 fdbg 写接口。

适用范围：上游来源及贡献者报告针对旧本地 HTTP 8484 端口、BA121T-30 M11 样例 ASW10kH-T3 Hybrid / AI-HB G2，具体其他型号与固件未经真机验证。新固件可能用 HTTPS 或不同响应，不能猜测或绕过 TLS / 认证。设备本地接口须已授权、已可达；不要改变设备控制/安全设置。

配置：
1. 由安装人员确认本地授权 IP/主机和逆变器 isn（上游提到已授权只读 /getdev.cgi?device=2 查询；P049 不主动访问或扫描。设备响应未回显序列号时，无法自动核验实体身份）。不在公共日志或提交里写真实 serial/URL。
2. 使用 configure.py profile --host HOST --isn ISN --out private-voucher.json 生成本地 0600 新文件。工具仅离线渲染，不发送网络请求。示例文档地址/REPLACE 值必须换成真实已批准配置；不覆盖已有文件。生成的 static_device_id 采用配置序号哈希及用途，P001 按端点+身份生成原始 device_number / remote_id，不能冒充厂家动态 UID。
3. 在实际 ThingsPanel 安装已经批准的 P001 1.0.0，管理员设置 HTTP_POLL_ALLOWED_CIDRS 为设备具体批准 IP/CIDR（禁止全网），接入点粘贴生成的 voucher；如表单要求 JSON 字符串，粘贴 poll_config 内对象。无源认证方案见固定原始配置，使用 auth none；不可尝试未授权凭证或降级。用 profiles.json 的对应只读 ModelDraft/legacy_thing_model 创建模型，实际绑定设备。真实平台安装/历史/在线/解绑尚待独立正式验收。
4. 只针对合成 fixture 验证：P001_REPO=/path/to/exact-cb80-checkout ./verify.sh。需要 Go toolchain 和本机 loopback mosquitto；有 ENCORE_DIR 可额外验证真实后端 native 模型，未提供时明确跳过。Go 1.22 的 vet 对虚拟新增文件 overlay 路径无法处理，P001 overlay 测试使用 -vet=off，真实 driver 未修改。Fixture serial 均人工合成。
TEST-RESULTS.txt：Dot Cloud Go1.22.12、Mosquitto 2.0.21（私人临时 package extraction，不开系统服务）实际 P001 4 个 profile、SDK mock 生命周期+MQTT wire -race 通过。私有 native backend 访问失效，模型草案存在但未执行 native core 校验。物理设备、正式平台、市场发布均不声称通过。
