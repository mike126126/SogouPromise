# C5 · 真实云服务联调

## 状态与边界

本次提供真实供应商预检工具，不代表真实供应商已通过。本项目尚未配置专用测试服务器、域名、测试桶及硅基流动所选模型。只在用户自有 Linux 测试机上运行，使用 C6 集成分支；禁止用实际用户录音或生产实例试验。不要将任何密钥贴到聊天、命令参数、GitHub 或日志。

## 部署准备

1. 准备一台 Linux amd64/arm64 自有测试服务器（systemd、Python3、Go 版本见 server/go.mod；安装宝塔/Nginx），至少满足实际暂存磁盘需求，建议测试用 2 vCPU/2 GiB RAM、40 GiB 磁盘；非性能保证。
2. 选择独立测试 HTTPS 子域名，DNS 指向测试服务器，宝塔配置 TLS。按 server-deployment-c4.md 从 develop/integration 构建并安装。仓库仍为私有，使用已有授权的 Git SSH/HTTPS 登录，不把 token 放到 URL。
3. 多吉云控制台创建独立私有测试存储空间，确认禁止匿名读和 CDN 公共访问；不要使用其他产品的存储空间。设置唯一随机小写前缀；首次正式配置后不应直接更换桶/前缀。
4. 在硅基流动控制台选择支持的 ASR 模型及明确的 chat model，核对价格、余额和录音隐私条款。密钥仅本地配置。

在测试服务器执行 sudoedit /etc/sogoupromise/providers.env，填写 deploy/providers.env.example 中所列变量；确保 root 0600。不要 shell source 配置。请勿在预检通过之前重启带真实配置的服务，避免现有队列意外调用模型。若是已有真实数据的实例，不得直接覆盖配置；本阶段只适用于独立新测试环境。

## 一次性真实预检（不访问本地业务数据库）

用 systemd transient service 读取私有配置，以服务用户运行；不会写入 SQLite、创建录音或改变已有队列。先只检查存储：

```sh
sudo systemd-run --wait --pipe --collect \
  --property=User=sogoupromise \
  --property=Group=sogoupromise \
  --property=EnvironmentFile=/etc/sogoupromise/providers.env \
  /opt/sogoupromise/current/sogoupromise --provider-check
```

预期 PASS doge_temporary_credentials_and_put、doge_anonymous_get_denied、doge_authenticated_full_read_sha256、doge_authenticated_range_read、doge_delete_and_authenticated_404，以及 SKIP siliconflow。仅创建随机 c5-probe 对象并尝试删除、验证不可读；异常或中断可能残留探针，按打印的独立探针键手动核对，不删除其他对象。未验证 404 即失败。此探针不验证历史版本删除、CDN 全部访问路径或供应商持续在线。

AI 预检使用刻意录制的非私密测试语音 MP3（建议 10–15 秒，如“这是搜狗之约的联调测试，星期五确认测试结果”），文件不超过 2 MiB 且 60 秒，支持现有 MP3 解析器，不要求提供真实 E1 私密录音。将测试文件放至服务账户可读取的隔离私有目录（例如 /var/lib/sogoupromise-c5-sample，权限 0700，文件 0600，所有者 sogoupromise；不得放入正式数据目录）。通过下列命令明确授权最多 1 次 ASR 与 2 次对话调用，可能产生费用：

```sh
sudo systemd-run --wait --pipe --collect \
  --property=User=sogoupromise \
  --property=Group=sogoupromise \
  --property=EnvironmentFile=/etc/sogoupromise/providers.env \
  /opt/sogoupromise/current/sogoupromise --provider-check \
    --probe-audio /var/lib/sogoupromise-c5-sample/test.mp3 --allow-ai-probe
```

必须同时传两个参数。不自动重试，不输出密钥、签名 URL、音频、原文或总结；仅报告各步骤状态。成功证明官方接口能返回非空结果，不证明内容准确、模型结构化展示或完整队列已验收。删除隔离测试音频由操作者决定。真实凭据缺失时不进行网络探测。

## 真实端到端验收清单

预检全部通过后，再在独立测试机启动配置好的服务，核对 healthz、HTTPS 和 PWA 登录。使用经过授权的测试 E1、非私密录音。
- E1P2 绑定：PWA 等设备实际注册；录音笔保持原厂录音能力。
- 录制短测试录音：MP3 先上传，远端完整 SHA256 验证后启动 ASR；WAV 并行同步；同一录音两个格式。
- PWA 播放、拖动进度、下载两个格式、比较 SHA256；原始转写、校对、默认总结及模板显示；手动修改后旧总结 stale，重新生成后核对。
- 重启后待办任务继续、成功段不重复普通重试；仅在明确同意费用后测试失败与重试。不要为了验证错误故意泄露密钥或耗尽余额。
- 用测试录音验证云端删除墓碑、防止重复上传、远端清理，原厂本机仍保留。不得测试未经验收的原厂写入或删除。
- 真实供应商和实际 E1 结果记录为独立验收；不要以 CI/mock/HTTP 200 代替真实结果。长录音与真机 PWA 视觉验收继续在 C7。

官方文档：https://docs.dogecloud.com/vcloud/api-tmp-token 、https://docs.dogecloud.com/oss/sdk-full-go 、https://docs.siliconflow.cn/docs/api/audio-transcriptions-post 。
