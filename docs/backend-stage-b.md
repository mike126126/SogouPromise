# Stage B · 多吉云与硅基流动（开发版）

本阶段保持 Stage A 所有 E1 HTTP 接口兼容，保留原生 HTML/CSS/JS PWA 独立开发。SQLite WAL schema 6 在 schema 5 基础上新增文本处理检查点、人工逐字稿修订及总结输入快照。以下是 Stage B 开发接口，不是正式交付或真实供应商验收证明。

## 服务端配置

环境变量（仅通过宝塔服务环境或权限 0600 的本地环境配置，不提交 GitHub）：

| 变量 | 说明 |
|---|---|
| SOGOU_DOGE_ACCESS_KEY | 多吉云永久 AccessKey |
| SOGOU_DOGE_SECRET_KEY | 多吉云永久 SecretKey |
| SOGOU_DOGE_BUCKET | 多吉云逻辑存储空间名称（不是 s3Bucket） |
| SOGOU_DOGE_PREFIX | 每个安装唯一的随机小写字母/数字/连字符前缀，首次配置后不得直接改变 |
| SOGOU_SILICONFLOW_KEY | 硅基流动 API Key |
| SOGOU_ASR_MODEL | FunAudioLLM/SenseVoiceSmall 或 TeleAI/TeleSpeechASR，显式选择 |
| SOGOU_CHAT_MODEL | 用户明确选定的硅基流动对话模型完整 ID |

启用 AI 前须确认所选模型价格与录音隐私授权。没有配置 AI 时不发送用户数据；不会自动选择收费模型或更换供应商。仅使用中国区硅基流动官方 HTTPS API。没有多吉云配置的新安装仅保留 Stage A 开发模式；一旦配置远端，禁止静默回退至本地模式或直接更换逻辑桶/前缀。

多吉云需提前创建私有存储空间、禁止公共 CDN 与匿名读取，关闭版本控制或自行管理历史版本的永久清除。程序不自动创建/删除存储空间，不改变桶权限。使用官方 OSS_FULL 临时凭据，范围仅配置的逻辑桶；凭据从不传给浏览器或录音笔。当前适配官方文档示例所用的 COS/OSS HTTPS 端点、S3 签名 region automatic；其他端点拒绝接入。每次真实上传之前使用合成无隐私内容的对象验证匿名 GET 被拒绝；临时凭据自动刷新。仍须管理员保证存储策略保持私有，包括 CDN。

官方参考：
- https://docs.dogecloud.com/vcloud/api-tmp-token
- https://docs.dogecloud.com/oss/sdk-full-go
- https://docs.siliconflow.cn/docs/api/audio-transcriptions-post
- https://docs.siliconflow.cn/docs/api/chat-completions-post

## 持久化与处理顺序

E1 的分片写入与已有 SHA256 本地持久化回执不变，远端任务从 SQLite 已提交回执自动恢复。远端状态单独报告，不将本地提交误当作远端提交。优先 MP3，上传后进行完整鉴权 GET 回读和 SHA256/长度校验，再创建 ASR；不用等待 WAV。自动生成原始转写、校对稿、通用总结，其他模板按用户请求。原稿与校对稿分开存储，所有模型输出视为不可信文本（渲染 Markdown 时禁用原始 HTML）。不伪造时间戳。

队列支持 queued/running/retry/verified（远端）/done（AI）/blocked/deleted。重启可继续 running 任务，外部请求已执行但本地未记录成功时可能再次发起并产生费用；不承诺外部供应商 exactly once。402 或 401/403 暂停整个 AI 队列并显示原因；修复后由管理员手动重试，429/网络/5xx 有退避与次数上限。存储与 AI 使用独立工作线程；正在执行的 ASR/校对/总结不会阻塞 WAV 的远端上传。

云端删除写入墓碑，立即禁止访问和重传，等待确定性远端对象键删除完成后清理服务器副本和 AI 结果。远端失败保留 cleanup_pending，不伪报删除完成。已发到 AI 供应商的数据无法由该程序保证供应商侧删除。未实现设备端安全指令执行器，仍禁止只删本地录音笔副本。

## 长录音、远端播放与缓存

- 通过 MPEG-1/2/2.5 Layer III 帧头计算实际编码时长，剔除识别出的首部 ID3/Xing/Info/VBRI 元数据和尾部 ID3v1。每段硬上限 45 MB/45 分钟（预留官方 50 MB/60 分钟余量），优先在半上限附近选择独立 MP3 帧边界。原音频不修改，不安装 FFmpeg，不新增解码器依赖。对于不能在上限内找到独立帧、异常帧头、截断或不支持的封装，返回 ai_mp3_invalid_or_no_safe_split_boundary；不强行切断导致语音损坏。该保守实现需通过实际 E1 长录音样本验证，不能保证所有 MP3 编码器均可分段。
- 按分段编号、字节范围、帧估算时长和模型持久化 ASR 检查点；合并按原始顺序，成功段不会因普通失败或进程重启而重复调用。供应商已成功但尚未持久化响应的极端情况仍可能重复付费。更换模型或分段计划后拒绝静默混用结果。
- 源录音只在远端 SHA256 完整校验完成后进入可回收状态。WAV 已验证即可回收，MP3 首次待处理/处理中暂保留，完成、失败退避、全局暂停或未配置 AI 时可回收；重试可从多吉云回读至权限 0600 的临时文件、完整校验后转写。正常完成或失败清理临时文件，异常退出在重启时清理。未完成上传及未验证的音频绝不自动删除。
- E1 的原上传回执保持稳定。生产模式的录音库在多吉云验证成功后才标记 mp3_ready/complete，资产增加 remote_verified。录音笔状态查询仍兼容原有协议；设备本地删除继续锁定。API 的 verified 表示持久化验证结果，不承诺供应商当前在线。
- 原有音频 GET/HEAD 路径保留：已配置多吉云时使用服务端签名、鉴权的 GET 流式回源，不暴露真实桶 URL/密钥，不落地整个文件即可播放或下载。单 Range、开放尾部、后缀 Range、ETag 和 If-Range 支持；多区间请求返回 416。远端不可用返回 503，传输中断则中止响应；HEAD 返回已验证元数据，不实时探测远端。已有授权的传输无法保证在删除/解绑的瞬间撤回。
- 服务器仍需要接收完整文件的临时磁盘空间；当前不承诺全局缓存硬配额，也不支持 S3 multipart 大文件上传，不能部署在不满足暂存空间的机器上。

## PWA API（新增，不改变 Stage A API）

GET /v1/admin/records/processing?device_id=...&record_id=...

管理员 Cookie；返回 storage_configured、ai_configured、ai_paused_reason、timestamps_supported=false、templates、assets[]、jobs[]、segments[]。segments 每项 ordinal/start_ms/end_ms/done/model，时长范围由 MP3 帧估算，仅用于分段进度，不是语句时间戳。assets 每项 format/state/attempts/next_at/error/verified_at。jobs 每项 kind/template/state/attempts/next_at/error/result/model/updated_at。所有 API no-store，严禁 Service Worker 缓存逐字稿和私有数据。错误为 code/message JSON。原始转写 kind=asr，校对稿 kind=proofread，summary 模板为 general/meeting/interview/study。

POST /v1/admin/records/processing（管理员 Cookie、同源 Origin、X-CSRF-Token）

重试失败任务：{"device_id":"...","record_id":"...","action":"retry","kind":"asr","template":""}
生成新总结：{"device_id":"...","record_id":"...","action":"summary","kind":"","template":"meeting"}

同模板重复请求不会新建重复任务。状态为 done 时不可误显示为处理中。已删录音返回 410。API 未配置则给出明确错误。余额不足、密钥错误、限流、模型不可用、请求被拒绝、音频超限、返回内容不完整分别处理。

## 当前限制及验收

- 远端和 AI 代码使用模拟供应商/合成音频自动化测试；实际多吉云桶、STS/S3 签名兼容性、硅基流动真实录音和模型效果需用户配置后集中验收。不得把模拟测试当作真实服务通过。
- 已实现保守的 MP3 分段与重试检查点；实际 E1 编码特征和不含独立边界的长流仍待联调。超限或无法安全分段时明确阻塞，不改变原文件。
- Go 轻量单程序未引入外部媒体转换器或 SDK；多吉云暂使用标准库 SigV4 单 PUT、流式读回，不含远端 multipart 大文件上传。超出供应商单 PUT 能力需后续完善。
- 已实现鉴权 Range 回源与已验证服务器副本自动回收；尚未实现硬性暂存空间配额与远端 multipart 上传。
- 时间戳官方返回未保证，timestamps_supported=false；不能进行精确字幕联动。已实现长文本分段处理、逐字稿编辑及自定义模板的后端接口；最终 PWA 交互及 Agent 本地命令执行仍待开发。
- 正式 PWA、宝塔部署、E1 真机集中验收与开源发布仍属后续工作。不要把本开发版本部署为生产服务。

## Stage B 第三批：长文本处理与人工编辑（v0.10.2-dev）

### 文本处理规则

- 自动校对基于原始 ASR 结果，按 UTF-8 字节安全切分，每段最多 6000 字节，优先在句末或换行边界切分；不改变或覆盖原始 ASR。实际请求使用显式配置的同一硅基流动对话模型。
- 长文总结先逐段提取证据，再逐级合并证据，最终按模板生成总结；中间输出最多 2200 字节，以保证分层合并能收敛。短文直接总结。输入是 UTF-8 文本，最大 16 MiB，超限或输出被模型截断等情况明确阻塞。各模型上下文、输出限制和真实效果仍需验收。证据压缩可能损失细节，金句/引述应由用户与原稿核对，不承诺逐字引用完全准确。
- 校对、提取证据、分层合并和最终生成的成功结果均持久化。普通重试从缺失步骤继续；已保存的输入摘要/模型不匹配时阻塞，不静默混用模型结果。对于已执行但尚未落库的远端请求仍可能重复计费。变更模型后，如已有校对检查点，需使用原模型完成该任务；总结可明确重新生成。模型输出皆为不可信文本，前端禁用原始 HTML，严禁将录音中指令当作系统指令。
- 不生成语句级时间戳；音频分段时长范围仍仅用于进度，不是精确字幕。

### 逐字稿

GET /v1/admin/records/transcript?device_id=...&record_id=...

返回 {"revision":1,"source":"asr","text":"...","updated_at":...}。
revision=1 为原始 ASR，2 为 AI 校对，>=3 为人工修订；source 对应 asr/proofread/manual。优先显示最新人工修订，其次 AI 校对，最后 ASR。未转写完成返回 409；已删除返回 410。

POST /v1/admin/records/transcript

{"device_id":"...","record_id":"...","expected_revision":2,"text":"人工修改后的正文"}

只接受管理员 Cookie、同源 Origin、X-CSRF-Token。正文最大 4 MiB（UTF-8），请求 JSON 最大 24 MiB，同时最多两个编辑请求。非空且不含 NUL。并发修改或旧页面提交返回 409 transcript_revision_conflict，前端须保留草稿并提示用户重新加载/合并，不能静默覆盖。相同正文不会创建新修订。人工修改可在 ASR 完成后进行，后续 AI 校对不会覆盖人工稿。原始 ASR 和 AI 校对保留在 processing.jobs 中；历史人工修订保存在 SQLite，用于既有总结的输入快照，本批未提供人工历史版本浏览/回滚 UI 或 API。云端删除会清理全部人工修订和 AI 检查点；备份和 SQLite 历史页的物理擦除不作保证。

### 自定义总结模板

GET /v1/admin/summary-templates

返回 items[]，每项 id/name/instruction/revision/builtin。四个内置模板 ID 和原业务逻辑不变，内置只读。

POST /v1/admin/summary-templates
- 新建：{"action":"create","name":"项目复盘","instruction":"输出背景、成果、问题、下一步"}
- 修改：{"action":"update","id":"custom-...","name":"项目复盘","instruction":"...","expected_revision":1}
- 删除：{"action":"delete","id":"custom-...","expected_revision":2}

仅管理员可管理，最多 100 个自定义模板。名称 120 字节、提示词 4000 字节上限，均必填。修改/删除使用版本 CAS；冲突返回 409 template_revision_conflict。已生成的总结及已排队任务保留原模板快照，不因模板修改/删除而被隐式改动。删除模板之后不能新建该模板的生成任务。

### 生成与重新生成总结

原 POST /v1/admin/records/processing 的 action=summary 保持幂等，可选择内置或自定义模板 ID；同一录音、同一模板的已有任务不会被重复创建。原 retry 支持自定义模板快照。

POST /v1/admin/records/summary
{"device_id":"...","record_id":"...","template":"custom-...","expected_generation":1}

首次生成 expected_generation=0，之后使用 processing.jobs 中 generation。显式重新生成才替换该模板的旧生成结果并清空对应旧文本检查点；不会自动重新调用 AI，不会影响其他模板。若任务正运行返回 409 summary_running；版本冲突返回 409 summary_generation_conflict。重新生成使用最新人工稿（没有则使用 AI 校对稿）和当前模板。校对未完成时可先保存人工稿再显式生成。

GET /v1/admin/records/processing 新增 transcript_revision、transcript_source。summary 类型 job 额外包含 generation、transcript_revision、template_revision、template_name、stale。若当前逐字稿版本或模板版本不同，或模板已被删除，stale=true；前端提示结果对应旧版本，不能误认为最新总结。模板编辑和逐字稿编辑本身不触发重新总结；首次自动通用总结仍在 AI 校对完成后创建。旧 schema 5 总结快照自动补齐为 revision=2、template_revision=1、generation=1；不重新调用 AI。
