# P050 sonnenBatterie：复用 P001，不新建独立插件
查重：ThingsPanel GitHub 264 仓（查重时实时结果），仓库/开放 PR/本机无 Sonnen 专属；公开资源中心可见20条无匹配（不代表全部私有/审批中）。P001 已有 read-only GET/JSON Pointer/scale，现代接口完全复用，legacy 网/电池净功率需要通用有限算术，不重复实现 HTTP/session/SDK/MQTT。
源证据：
- EVCC immutable 458a0261dd771587cf944ce4dc2971eade9f9942 templates/definition/meter/sonnenbatterie.yaml（/api/v1/status, port8080, GridFeedIn_W ×−1, Production_W, Pac_total_W, USOC）和 templates/definition/meter/sonnenbatterie_eco56.yaml（/rest/devices/battery, port7979; M39−M38, M41, M03, M37, M34/M35 ≤ S65 保护再作差，M31, M30）。EVCC MIT 参考；未使用 Write API/控制部分。
- 厂商当前本地设备 Dashboard Software-Integration API 文档需设备管理员授权现场核对；没有取得制造商公开可验证的 legacy 字段完整原始文件。公开的合作方 my-gekko Eco 8 文档（https://wiki.my-gekko.com/de/media/tut_sonnenbatterieeco8_de_original.pdf）支持 v1 status GET；非厂商原始旧版字段手册。legacy 的计量单位及保护逻辑按明确固定参考，不能视作真机证据。
## 使用
只开启设备本地 Read API，不启用 Write；配置真实已授权的 IP，管理员 allowlist 精确 /32 或 /128，标准 P001 官方安装与租户服务访问；替换静态 device ID 为稳定系统识别。示例现代 examples/sonnenbatterie-modern-voucher.json（无 token，按固定参考）、legacy examples/sonnenbatterie-eco56-voucher.json（**仅 draft weighted extension**）。若实际设备要求认证，优先安全隔离网络、独立 P001 auth 表单，禁止把真实 token 写到例子/日志中。
- 现代：实际 GET 模拟验证 -325 W grid、1800 W PV、-500 W battery、64% SOC；无控制，使用现有 1.0.0 runtime 原码测试通过。
- legacy：已接入 draft weighted_terms + explicit sentinel substitution（数字 M34 1200 > S65 1000 → 0，M35 350 → net -350 W；grid 500−200=300 W；电量/USOC按参考）。缺/无效 bound 或 term 必选字段无上报，不把网络/解析错误转成0。实际测试只使用人工合成样本。
- 不使用 /api/v2/configurations、setpoint、legacy PUT/C06/C24；无管理控制。
- 本分支实际隔离 Linux v1.4.10 试验使用 P001 candidate 1.0.1-lab.p050，**不改官方 P001 1.0.0**，不发布镜像/市场，未进行真机验收。只有真实 API gate 完成后才可宣称 candidate 平台验收通过。
