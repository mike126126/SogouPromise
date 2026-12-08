# 搜狗之约 · Stage A 后端接口（2026-12-07）

面向正在并行开发的原生 HTML/CSS/JS PWA。本文件描述实际已实现的接口，不代表 E1 端具备全部文件命令执行能力。尚未接入多吉云与 AI，**不能当作正式开源发行版**。旧 server/web 中的 PWA 是局域网测试页面，公网后端不会提供它。

## 1. 安全与身份

- 同源 HTTPS；严格拒绝非 HTTPS、错误 Host 和不受信代理的明文请求。
- 管理员 POST 必须带 Origin (当前 HTTPS 域名) 与 X-CSRF-Token；登录后自动设置 Secure、HttpOnly、SameSite=Strict 的 __Host-e1_session Cookie（12 小时）。
- 每台设备独立 Bearer 令牌，仅有访问自身录音的权限；前端不持有设备令牌。
- 所有 API Cache-Control: no-store。**PWA 的 Service Worker 不能缓存用户录音、音频响应、Cookie 或私有 API 数据。**
- 唯一录音 ID 为 (device_id, record_id)；device_id 是 32 字符十六进制、record_id 是 64 字符十六进制。同一 record_id 在不同设备是不同数据。
- API 错误 JSON：{"code":"revision_conflict","message":"Recording changed; reload and try again."}。HTTP 400/401/403/404/409/410/503，请原样体现具体原因；原厂传输 v1/v2 错误仍保留原协议格式。
- 标识符校验、录音归属、操作幂等都由后端完成。不能用用户名称或原厂文件路径作为对象键。

## 2. 管理员账户/绑定

| Method | Path | Description |
|---|---|---|
| POST | /v1/admin/login | Body {"username":"admin","password":"..."}，返回 {"csrf_token":"..."} |
| GET | /v1/admin/session | 已登录恢复 csrf_token，刷新后可继续使用 |
| POST | /v1/admin/logout | 注销会话，需 CSRF |
| GET | /v1/admin/devices | 设备列表（包含已解绑设备） |
| GET | /v1/admin/devices/library-status | 所有设备本地存储与命令支持状态，可按 device_id 筛选 |
| POST | /v2/admin/pair/approve | 用户扫描 E1P2 二维码，沿用已验收中转绑定 |
| POST | /v1/admin/devices/revoke | Body {"device_id":"..."}，解绑不删除录音，同时撤销尚未完成的设备命令 |
| GET | /healthz | 检查数据库，不返回用户个人信息 |

保留既有设备协议：/v2/pair/start, /v2/pair/poll, /v2/pair/cancel, /v1/devices/enroll, /v2/device/status, /v2/device/unbind, /v3/sync/record, /v1/uploads/status|chunk|commit。**正式路由不公开旧版局域网直连 /v1/admin/pair/grant**。

## 3. 录音列表/播放/下载

| Method | Browser API | E1 API | Description |
|---|---|---|---|
| GET | /v1/admin/records | /v3/device/library | 列表分页和筛选 |
| GET | /v1/admin/record | /v3/device/library/record | 单条录音 |
| GET | /v1/admin/records/audio | /v3/device/library/audio | HTTPS Range / HEAD 音频，带 ETag 和 X-Content-SHA256 |
| GET | /v1/admin/records/categories | — | 分类名称去重列表 |
| POST | /v1/admin/records/action | /v3/device/library/action | 更改元数据/文件生命周期 |
| GET | /v1/admin/records/commands | /v3/device/library/commands | 操作历史；设备只拉待办指令 |
| POST | — | /v3/device/library/ack | 操作执行结果 |
| POST | — | /v3/device/library/report | 实际本地文件存在状态 |
| POST | — | /v3/device/library/status | 设备空间占用与所支持的命令 |

GET /v1/admin/records?device_id=DEVICE_ID&q=会议&category=工作&limit=20&offset=0

- device_id 可省略（管理员代表全部设备），设备端必须指定所属设备。q 是不区分大小写的名字包含搜索；category 为精确筛选。
- limit 默认20（1~100），offset 默认0（最大1000000），返回 {"items":[Record...],"total":2,"limit":20,"offset":0}。默认不显示已删云端录音；include_deleted=1 可包含墓碑数据。
- Record 格式及示例：

    {
      "device_id":"11111111111111111111111111111111",
      "record_id":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
      "record_type":1,"created":"2026-12-07 10:00",
      "name":"会议记录","category":"工作","revision":3,
      "local_state":"present","cloud_deleted_at":0,"cleanup_pending":false,
      "cloud_state":"complete","local_delete_allowed":false,
      "assets":[
       {"format":"mp3","size":1234,"sha256":"SHA256","offset":1234,"verified":true},
       {"format":"wav","size":4567,"sha256":"SHA256","offset":4567,"verified":true}
      ]
    }

- MP3/WAV 是一个录音的两个 assets；record_type=7 是语音备忘录（仅 MP3 也可 complete）。
- cloud_state: uploading / mp3_ready / complete / deleted；local_state: unknown / present / absent。
- 创建时间 created 原样来自设备，本阶段不擅自推断时区或规范；搜索/列表的时间排序受此限制。
- **local_delete_allowed 在 Stage A 恒为 false**：本地磁盘已经验证完整 ≠ 私有远端多吉云已经可靠保存。不能提示用户安全删除本地文件。
- GET /v1/admin/records/audio?device_id=DEVICE_ID&record_id=RECORD_ID&format=mp3；增加 download=1 会提供附件下载响应。播放用会话 Cookie；音频支持浏览器 Range 与 HEAD，设备端从自身授权 API 下载，**还没有实现 E1 本地恢复写回**。
- 当前 Go 进程只保存私有磁盘对象，后续 Phase B 接入多吉云私有桶与可用性校验；真实录音不会放到公共对象。

## 4. 双端文件管理操作

POST /v1/admin/records/action （设备端同样采用 /v3/device/library/action）：

    {
     "device_id":"11111111111111111111111111111111",
     "record_id":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
     "request_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
     "action":"set_category",
     "category":"工作",
     "expected_revision":1
    }

- request_id：随机16字节，小写 hex 共32字符；相同操作重试使用相同 ID；同 ID、不同内容会 409 request_id_conflict。
- 每条录音 revision 单调递增；过期返回 409 revision_conflict，需重新加载记录。
- set_category：管理员直接更改云端分类，无原厂文件操作。设备客户端仍可独立改名/同步状态。
- rename：管理员先写云端名称并记录 pending 命令，等设备回执才显示完全同步。设备自身通过 action 改名可直接更新云端元数据；**此时设备端应先安全更新原厂文件，再向服务端同步**。
- delete_cloud：仅删除云端文件并写持久 tombstone，禁止上传重传复活，保留录音笔本地。此操作不可撤销。
- delete_local：本阶段统一拒绝 409 remote_storage_not_verified；Phase B 必须验证多吉云私有远端副本后才能准许删除本地。
- delete_both：需完整录音和设备能力；管理员先发待办命令，等设备确认本地已删除，服务器才删除云端音频。
- restore_local：需已确认云端录音、设备能力及本地可写；设备将来通过私有下载 API 取回文件并确认恢复后回执。
- 已解绑设备不能接受新增远程改名、删除、恢复命令；旧绑定未完成指令在解绑时被撤销。
- **当前验收 Agent 没有实现文件执行器**，服务器拒绝向尚未宣告能力的 E1 发真实文件指令，HTTP 409 device_upgrade_required。PWA 应把本地改名、删除、恢复等按钮标记为“设备端适配中”，禁止声称功能已上线。

设备新增能力宣告（尚未集成到验收 Agent）：

POST /v3/device/library/status

    {
      "device_id":"11111111111111111111111111111111",
      "protocol":1,
      "capabilities":["rename","restore_local","delete_both"],
      "storage_used_percent":85
    }

返回：device_id、protocol、capabilities、storage_used_percent、storage_alert、reported_at。空间未知为 -1，80%~89% 为 warning，90% 以上为 critical。服务器不伪造真实设备用量。

设备拉指令：GET /v3/device/library/commands?device_id=DEVICE_ID&limit=20&offset=0。

设备执行成功后 POST /v3/device/library/ack：
    
    {"device_id":"...","request_id":"...","state":"applied"}

失败回执 state=failed 且必须包含非空 error；成功禁止在尚未真实更改设备时伪造 applied。重复回执幂等。设备可通过 /v3/device/library/report 上报：

    {"device_id":"...","record_id":"...","expected_revision":1,"local_state":"absent"}

仅更改本地状态，不影响云端文件或上传回执。

## 5. 启动与部署边界

密码从标准输入读取，不要出现在命令行参数和日志中。CLI 提供：

- --data-dir PRIVATE_DIRECTORY --init-admin USERNAME
- --data-dir PRIVATE_DIRECTORY --reset-password USERNAME（请先停服务）
- --serve --data-dir PRIVATE_DIRECTORY --origin https://your.domain.example --listen 127.0.0.1:8080 --behind-proxy
- 直连 TLS 模式：--serve 配合 --tls-cert/--tls-key/--listen 0.0.0.0:8443

宝塔 HTTPS 代理必须正确传递 Host 并覆盖 X-Forwarded-Proto=https；Go 明文监听只能绑定 loopback，禁止 0.0.0.0 直连。服务端私有数据目录权限 0700，单进程互斥，SQLite WAL，同一个数据目录持久化所有 sqlite、WAL、文件。GET / 返回 503（前端待集成），不会暴露历史联调 UI。

Go Agent 已保留原私有 IP CA 验证流程，并增加公网域名系统 CA 验证。不进行证书忽略校验或降级 HTTP。

## 6. 阶段 A 已完成与限制

- 已实现并通过本地 Go 集成测试：账号初始设置/密码重置、登录/会话恢复、HTTPS 多设备身份隔离、v2 中转绑定、录音元数据、同录音双文件、MP3 优先、音频范围读取与下载、分页/筛选、分类、命令持久化/回执、空间上报接口、SQLite 原旧库迁移、删除墓碑恢复。
- CI 采用 GitHub Actions Go 1.27、锁定 Go modules；只自动测试软件，不替代用户已完成的 E1 真机验收。
- 未完成：多吉云的可靠私有存储、硅基流动/AI、Agent 端安全执行原厂文件修改/删除/回存、最终 PWA、宝塔正式部署、一键安装/恢复、最终真机集中验收。

## 网页安装：管理员存储与 AI 配置（集成分支）

`GET /v1/admin/settings/providers`（管理员会话）返回 `storage_configured`、`storage_mode`（空字符串、`local` 或 `cloud`）、`bucket`（仅云存储）、`local_path`（程序决定的路径）、`ai_configured`、模型设置。仅本地存储已启用时附加 `local_storage_available` 和可获得的 `local_free_bytes`；不返回密钥。

`POST /v1/admin/settings/providers` 需管理员会话、CSRF 与正确 Origin：
- `{"action":"storage_test","storage_mode":"local"}`：使用合成对象检测专用本地目录，不启用存储。测试可能初始化目录与本地密钥，但不保存配置。
- `{"action":"storage_save","storage_mode":"local"}`：重新检测后保存本地存储身份并启动既有持久存储队列。无需路径及云密钥。
- `{"action":"storage_save","storage_mode":"cloud","bucket":"…","access_key":"…","secret_key":"…"}`：保留原多吉云行为，测试用 `storage_test`；旧客户端省略 `storage_mode` 默认云存储。
- 已配置模式不可直接改为另一模式（409），保留原数据。AI 的 `ai_models`、`ai_save` 保持既有协议，可与任一存储方式配合；未配置存储时不可保存 AI。保存后返回不包含密钥的状态。
- 播放、下载、删除及同步沿用原 API 和设备协议。原 API 中的 `remote_verified` 与 `cloud_state` 继续沿用，表示服务端所选永久存储（而非强制使用外部云）。

