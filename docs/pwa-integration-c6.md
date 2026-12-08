# C6 · V4.0.8 集成候选

本次在 develop/integration 完成前后端集成代码，原始 prototype-v4.0.8 与 develop/pwa 保持原样。frontend/app 是正式源码；server/pwa_app 是逐文件同步的 Go embed 输入，CI 使用 diff 校验，两者不能独立编辑。只发布白名单静态文件，旧 server/web 保持 LAN 专用。启动根路径显示登录，只有管理员 Cookie/CSRF 授权后请求真实录音；本机模式仅访问用户导入的浏览器资料。服务端私有数据不存入 IndexedDB、localStorage 或 CacheStorage；云端草稿只留内存，离开、刷新或会话失效前需保存/复制。静态壳独立版本更新，API/音频不被 Service Worker 缓存。原型动态 style 属性继续使用，生产脚本 CSP 仍仅 self。

## 真实能力映射

- 管理员登录、会话恢复、注销；以实际登录与 API 结果呈现网络/服务状态。
- 录音分页读取（每页100，客户端最多100000条；不冒充完整结果）、多设备复合ID、搜索/排序/收藏、分类、详情、MP3优先播放、已验证 MP3/WAV 附件下载。录音时长依赖实际浏览器音频元数据，未取得之前显示未知，时长排序仅对已知时长有意义；波形仍是原型示意，不声称真实声学数据。服务器录音共享通过下载后系统分享，不公开桶或签名链接。
- 原型本地导入、离线播放、文字编辑、备份/迁移保持仅本机，不自动上传；云端录音不进入本机备份。不自动迁移 Sites 域名上的数据，不加载演示数据。不提供 PWA 本机录音上传到 AI 的虚假成功。
- 设备 E1P2 完整码/二维码照片识别及服务器授权，轮询真实注册后才报告成功；多设备状态、上次上报、设备用量/预警、解绑。已绑定不等于在线。自动同步为浏览器刷新偏好；仅 Wi-Fi 上传由录音笔管理。原厂改名/删除/恢复能力仍受 C1 安全门槛和服务器拒绝保护；仅云端删除、分类可真实执行。设备端命令排队不等于执行成功。
- 多吉云远端校验及硅基流动真实 ASR/校对/总结任务状态；显示失败与重试、服务未配置。原始稿、AI 校对稿、人工修订独立，人工段落、说话人及时间标记随 revision 持久化；模型没有可靠语句时间戳，不能自动补造。支持十个 V4.0.8 模板（smart 对应 general），额外保留旧 meeting/study 两个兼容模板；后端保留旧 interview ID。自定义模板 CRUD、选用、生成、重新生成、过期提示。模型输出按可识别标题分区，不可识别文本保留原样，全部转义，不渲染模型 HTML；任务标记按总结代际保存，真实模型格式仍须验证。
- 服务器地址只读，服务器暂存空间与设备容量分别显示；保留原安装、应用壳、更新、移动导航、系统返回与本地缓存逻辑，待真实浏览器/设备验收。

## 新增 API / schema 7

GET /v1/admin/pwa/preferences?limit=100&offset=0 返回 items，含 device_id、record_id、favorite、template。POST 同路径，body {device_id,record_id,action:"favorite",favorite:true} 或 action:"template",template:"medical"。单录音 GET ?device_id=...&record_id=...&template=... 返回 done[]；POST action:"todo",template,generation,key(64hex),done。服务端仅接受当前已完成总结代际，最多100条标记。无身份凭据返回403，POST同源/CSRF，删除录音清理偏好及人工标注。

原 transcript POST 增加可选 segments:[{start:秒数或null,speaker:"",text:""}]，text 必须是按换行连接的段落文本；与人工修订同事务落库，GET 返回已保存的人工标注，旧接口兼容。原始 ASR 不添加假标注。

SQLite schema 6→7 增加三个表，原有数据不覆盖。C4 管理器有意拒绝跨 schema 自动升级，若已安装 C4 必须先离线备份并制定明确迁移，不能直接强制回退；当前尚未部署 C4 生产实例。新安装可直接使用 C6 候选。API 版本和 E1 传输协议不改变。

## 验收范围与剩余限制

CI 包含 Go 集成回归、嵌入静态文件与源文件一致性、JS 语法、管理员访问控制、偏好/模板/人工标注等。不能将模拟数据测试视为真实多吉云/硅基流动/E1 或全面视觉对照通过。C5/C7 需真实域名、私有桶与 API、实际移动 Safari/Chrome、长录音、设备原厂写入、全量视觉交互验收。保留原型作为唯一设计基线。本次不改 main/develop/backend/develop/pwa、不部署生产、不发布。
