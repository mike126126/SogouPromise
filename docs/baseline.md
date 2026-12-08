# 已验收开发基线与边界

> 本文保留 2026-12-07 历史开发基线，不是当前首发能力清单。0.14.11 候选范围见 [CHANGELOG](../CHANGELOG.md)、[最新验收](feedback-round3-acceptance.md) 及 [E1 安装说明](device-maintenance-c3.md)。

## 设备及服务端

2026-12-07，Runtime 01 + ClockFix 真机通过；Mac 全量 Go Agent 单元测试以及此前服务端测试均由用户在真实 Go 环境执行。真实无线 HTTPS 离线重启补传完成，最终验证报告为：
`LIVE_REPORT records=2 complete=2 pending=0 verified_assets=4; SQLite and committed disk SHA256 checked`。

导入来源：已验收 Agent 0.10.1、Runtime 01 Server 0.8、UI11 + ClockFix CloudPanel。工件原样保留主体业务逻辑，测试用局域网地址替换为合成网段；历史安装模板使用显式 E1_SERIAL 环境变量选择设备，去除开发者实际硬件序列号。服务端仍有限定单台已绑定设备和私有 LAN 来源的 fixture gate，严禁直接当成公网生产服务。开发机实际证书、凭据、SQLite、音频和固件均不入库。

## UI 源码与校验

自定义独立 QML 组件在 device/ui/components。原厂资源中被替换的 75 个页面采用差量 JSON：`copy` 是本地原始 UTF-8 字符串中的起点和长度；`insert` 是新插入的文本。不分发整份原厂 QML、ELF 或完整压缩资源槽。重建前后严格核验 OEM、各资源、压缩槽和最终 ELF SHA256，失败拒绝输出。开发时在本机真实 OEM 上重建验证，不接触设备。

```sh
python3 device/ui/build_ui.py --oem /path/to/your/SogouE1.original --output /path/to/private/SogouE1.patched
```

固定固件、资源槽容量及 zlib 输出均要求精确匹配；若不同压缩器生成不同字节，工具拒绝构建。此命令只写一个新本地输出文件，不安装或刷机。设备保留原厂程序；启动覆盖位于 userdata，未知 firmware/launcher 拒绝修改，异常回原厂。历史测试脚本模板缺少打包后的占位符材料，不能直接执行。正式通用安装和升级、恢复工具待后续集中交付。当前已经安装成功的设备不需要重新安装。

## V1 设计边界

- 原厂录音算法、麦克风、暂停、继续、Mark、录音定位/场景/降噪/震动等原生基础功能与语音备忘录保留。
- 完成录音后自动传 MP3，先触发 AI，再后台传未降噪的 WAV；文件成对归于同一录音，备忘录独立；历史录音明确授权才同步。暂停、录音、保存与文件变动期间不做音频上传；断网重启恢复；默认不删本地录音。
- 自托管单管理员、强密码、终端重置、多录音笔、设备归属隔离；HTTPS 扫码绑定、解绑、域名可在设备修改无需重装。已验收测试协议作为兼容基线，不擅自改变。
- Go 单程序内嵌 HTML/CSS/JS PWA，SQLite WAL；正式 UI 以用户确认设计为准。移动端/离线启动、登录与私密缓存、系统返回/PWA 安装更新按既定规范。PWA 带录音列表、搜索、分类、播放、校对、带时间戳的文本联动、总结模板及 MP3/WAV 下载。
- 双端改名与列表一致；本地删除和云端删除语义分离，云存档必须已验证才能仅删本地，设备空间 80%/90% 提醒、云端文件按需下载；设备只能查看自己的文件。
- 多吉云私有存储，签名访问；硅基流动转写与摘要，模型/API 额度可配置。额度不足明确提示，禁止静默切换收费供应商。云服务尚未接入。
- 宝塔可视化部署、自定义域名 HTTPS，数据库和音频备份由自托管者管理，文档说明；最终 GitHub 开源发行。真实录音/API Key/私钥绝不提交。
- 播放音乐、Mark 长按语音搜索和录音时实时转写等第二阶段探索，不在当前后台集成范围。

## 现有协议

设备配对和生命周期使用 `/v2/pair/start`、`/v2/pair/poll`、`/v2/pair/cancel`、`/v2/admin/pair/approve`、`/v1/devices/enroll`、`/v2/device/status`、`/v2/device/unbind`。管理端登录为 `/v1/admin/login`。上传使用 `/v1/uploads/status`、`/v1/uploads/chunk`、`/v1/uploads/commit`，身份包含 device_id、record_id、format、size、sha256，分片 256 KiB；状态和回执必须验证。以对应 Go 实现及测试为准。正式录音库、AI 与浏览器 API 另行定义后供前后端并行使用。

## 分支

main 保留验收基线；后端和 PWA 独立开发分支，避免未验收代码混入 main。正式发布前确认授权/许可证及第三方资源和依赖，审核提交历史，公开仓库必须由维护者确认。
