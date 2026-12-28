# T215–T220 免费设备模板工作包
本组 3 份部分只读草稿（4 个配置/7 字段），另 3 项明确阻塞，均不单独创建插件仓。依赖已审批 P001 1.0.1 精确源 3f4a5f41，T218/219 沿用 P069 的 P001 复用方案，不重复建 Zendure 本地插件。
- T216 Youless LS120 >=1.6.0：官方 /e 单元素数组，grid/P1 与 PV/外置 S0 分开，电量按两个费率求和，源 UTC 秒时间戳。/f 相数据缺少时间戳且可能返回不支持的零值，暂缓。源 1.5.0 范围未确认。
- T218 Zendure 3CT：官方 ZenSDK 支持本地 GET 及该型号；固定 MIT 源为 flat total_power，厂商未明确该型号字段单位/方向，因此仅 raw 数字，无 W 或 import/export 结论；待精确固件与真实测量确认。
- T219 Zendure SolarFlow 800 Pro：官方 ZenSDK 最新型号和 RO solarInputPower W，按固定源 nested properties 字段，限 PV 输入。
- T215 whatwatt /report 商业 Plus+ 许可；不将设备许可当作免费。
- T217 Youliq 自签证书和官方第三方 endpoint 权限尚未验证；不禁用 TLS。
- T220 Shelly Plus Add-On：已存在 P045 未实现温度组件，需扩展原插件、保留 Digest；不绕过认证、不伪造模板。
## 使用和验收
只在业主合法授权并已启用的局域网 API 情况下使用，由运营方配置精确 CIDR，默认关闭的 Zendure 本地 API 不进行任何配置改变。使用独立稳定绑定、替换文档示例地址、严禁自动扫描/实际访问设备、共享明文权限、控制。P001 HTTP GET，拒绝缺测、异常、HTTP 401/403/503；T216 保留源时间戳但 P001 无当前 freshness 范围 gate，过旧数据需独立验证/过滤。T218/219 无设备采样时间，仅采集时间；不可据此证明新鲜。字段有效范围/设备开通状态待实际联调。不能将缺失转零，无法证明尚未接入的物理输入真实为零，不作结算。 
离线执行 python3 build_templates.py；设置 P001_REPO 为批准的 1.0.1 (3f4a5f419ca369aee60238ba561fdfd55ea7d662)，ENCORE_DIR 为 backend encore-api 3b137726，运行 bash verify.sh。实际原始 P001 runtime HTTP fixture 正负/合法零、sum、源时间戳、缺失/错误/空数组、多记录、401/403/503 及恢复，并实际 backend native schema validation。无平台导入、正式发布、真机、生产操作。
