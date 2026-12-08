# C5 · 语音识别模型设置

三种可选模型按 Diarize、Ultra、SenseVoiceSmall 排序，首次无显式配置默认 Diarize。使用自绘单选列表，名称下显示场景说明，不使用系统 select。仅管理员 HTTPS/CSRF 可保存，SQLite schema 8 添加 asr_settings。保存偏好立即影响未开始的新 ASR 任务；已登记 model 的任务（包括重试、断点分段）保留原模型，避免跨模型混用。已有环境变量明确指定的模型仍作为初始设置（旧 TeleSpeechASR 可继续运行，但不在新选择列表中）。

CLI provider-check 仍使用环境配置，不读取业务数据库，若要验证 PWA 所选模型须用对应环境变量进行显式预检。模型选择不调用外部 API、不自动重试或切换其他模型。Diarize 的 API 返回结构和实际说话人分离效果尚未真实验证；当前仍仅处理 text，不凭空标注时间/人物。密钥与多吉云完整可视化配置属于后续独立重构，当前密钥继续服务器环境配置。schema 7→8 为新增表，C4 工具拒绝自动跨 schema 升级，现有实例须明确备份及迁移；无生产部署。

官方模型说明：https://cloud.siliconflow.cn/open/models；价格：https://siliconflow.cn/pricing（不保证永久免费）。
