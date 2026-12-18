# 安全说明 / Security Policy

如果发现安全漏洞（如路径穿越、软链逃逸、认证绕过或只读挂载失效等），请不要在公开 Issue 中直接贴出利用方式，建议通过本仓库的 **GitHub Security Advisories**（*Security → Report a vulnerability*）私下反馈，并附带受影响版本、部署方式和脱敏后的复现步骤。

## 内置安全边界

- 首次部署必须设置至少 8 位管理员密码（Argon2id 哈希存储 + `HttpOnly` Cookie + 按 IP 登录失败限制）。
- 所有文件操作限制在配置的 `allowlist_roots` 白名单内（空配置默认拒绝访问）。
- 默认 Docker Compose 不申请 `privileged`，宿主机挂载由伴随脚本处理。
- 取消分享副本前强制核验 `nlink >= 2` 与受保护主库路径，避免删掉最后一份原件。
