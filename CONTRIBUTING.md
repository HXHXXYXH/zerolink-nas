# 参与贡献 / Contributing

欢迎提交 Issue 或 Pull Request。提交代码前请留意以下几条基本原则：

1. **不要引入后台定时扫盘**：不要在后台起定时任务遍历用户数据目录；自恢复逻辑只读内存中的 `/proc/mounts`，目录与分身查找全部按需触发。
2. **保持前端完全离线**：`web/static/` 下不要引入外部 CDN（`web/embed_test.go` 会自动拦截）。
3. **路径均须经过沙箱校验**：所有涉及文件系统路径的 API 必须先调用 `Sandbox.ResolveExisting` 或 `Sandbox.ResolveTarget`。
4. **防误删约束**：取消硬链接必须校验 `nlink >= 2`、主库保护目录与活跃只读挂载排除；`remount,ro,bind` 失败时必须回滚 `umount`。
5. **兼容 QNAP QTS**：`scripts/` 与 `packaging/qpkg/shared/` 下的脚本保持 POSIX `/bin/sh` 写法并通过 `shellcheck`，不要改动 `autorun.sh`。
6. **不要提交隐私信息**：测试与示例配置统一使用通用占位路径，不要包含真实 IP、私人目录名、密码或 Token。

本地验证命令：

```bash
go vet ./...
go test -v -count=1 ./...
```
