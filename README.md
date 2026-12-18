<div align="center">

# ZeroLink-NAS

**零额外物理存储的 NAS 硬链接（Hard Link）与内核级只读 Bind Mount 图形化管理工具**

专为 **QNAP（威联通）QTS** 深度优化，同时兼容通用 Linux NAS · **~7.5 MB 单二进制** · **100% 离线零 CDN** · **休眠盘友好**

[简体中文](./README.md) | [English](./README_EN.md)

[![CI](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml)
[![Release](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/release.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-38bdf8.svg)](./LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8.svg)](https://go.dev/)
[![Docker Multi-Arch](https://img.shields.io/badge/Docker-amd64%20%7C%20arm64-2496ED.svg)](https://github.com/HXHXXYXH/zerolink-nas/pkgs/container/zerolink-nas)
[![QNAP QPKG](https://img.shields.io/badge/QNAP-Native%20.qpkg-10b981.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)

</div>

---

## 为什么做 ZeroLink-NAS？

在 QNAP QTS 及绝大多数 Linux NAS 中，存在一个非常普遍的「**一份源数据、多角色差异化只读复用**」痛点：

- **家庭 / 个人多账号隔离**：主力账号包含影视、学习资料、软件库、个人照片与敏感凭证；家人共享账号需要直接读取影视/学习/软件，但必须**彻底隔离隐私目录**且**绝对不能误删改原件**；客厅智能电视（TV）只需要一个极简、纯净、全局只读的影视入口。
- **PT 保种与 Emby / Jellyfin / Plex 媒体库整理**：下载器保持原始保种目录结构，媒体库需要整洁的命名与刮削结构——直接复制会让 TB 级硬盘瞬间翻倍爆满。
- **团队只读资料分发**：维护者持续更新主库，协作成员实时只读查阅或按需提取单文件，无需翻倍存储成本。

原生 SMB / File Station 权限通常只能精确到「共享文件夹」层级；而 Linux 软链接（Symlink）常被 SMB / File Station 跨共享拦截且源目录改名即断链。**ZeroLink-NAS** 用一套现代轻量 Web GUI 统一封装 **Kernel Read-Only Bind Mount（整目录实时只读映射）** 与 **POSIX Hard Link（单文件/子目录精准硬链接）**，实现 **0 字节额外物理存储、内核级防误删改、重启自愈、关机安全卸载**。

---

## 双引擎架构原理

```mermaid
flowchart TB
    subgraph Source["同存储卷主库（例如 /share/CACHEDEV1_DATA/MainLibrary）"]
        DIR_PUB["公开可复用子目录\n（持续新增文件：Movies / Courses / Software）"]
        DIR_PRIV["隐私隔离目录\n（Private / 个人照片 / 敏感凭证，整目录拦截）"]
        FILE_ONE["隐私目录中偶发需分享的单个文件"]
        DIR_PRIV --- FILE_ONE
    end

    subgraph EngineA["Engine A：Kernel Read-Only Bind Mount（VFS 挂载层）"]
        BM["mount --bind SRC DST\nmount -o remount,ro,bind DST"]
        GUARD["自愈与安全层\n• 纯内存 /proc/mounts 巡检（不唤醒休眠盘）\n• /etc/rcK.d/K01* 关机优先安全卸载"]
        BM --- GUARD
    end

    subgraph EngineB["Engine B：POSIX Hard Link（ext4 / NTFS inode 层）"]
        HL["同卷 os.Link / cp -al 语义（共享同一 inode）\n• 严格校验 st_dev 同卷\n• 可选 chmod a-w 防原地覆盖\n• 同 inode 全卷按需反查与安全解绑"]
    end

    subgraph Targets["目标共享文件夹（配合 SMB ABE 隐身隔离）"]
        T_SHARED["共用只读共享（Shared/FromMain）\n• 实时只读子目录 + 单文件硬链接区"]
        T_TV["客厅影音共享（MediaTV，全局 RO）\n• 实时只读影视目录 + 单片硬链接区"]
    end

    DIR_PUB -->|"0 额外空间 · 新增秒同步 · 内核级 EROFS 只读"| EngineA
    EngineA --> T_SHARED
    EngineA --> T_TV
    FILE_ONE -->|"0 额外空间 · 精准单文件 · 删分身不伤原件"| EngineB
    EngineB --> T_SHARED
    EngineB --> T_TV
```

### 方案边界对比

| 维度 | Engine A：只读 Bind Mount | Engine B：硬链接（Hard Link） | 普通复制（Copy） | 软链接（Symlink） |
|---|---|---|---|---|
| **额外物理存储占用** | **0 字节** | **0 字节** | 100%（翻倍） | 极小 |
| **源目录新增文件自动同步** | **秒级实时同步** | 仅对链接瞬间已有文件生效 | 不同步 | 同步 |
| **防目标用户误删源文件** | **VFS 内核级 `EROFS` 强拦截** | **删除链接仅 `nlink - 1`，原件无损** | 独立 | 易因权限误删 |
| **防目标用户原地改坏源文件** | **内核级禁止写入** | 共用物理块（配合目标共享 RO 或可选 `chmod a-w`） | 独立 | 同源文件 |
| **SMB / File Station / TV 兼容** | **100% 原生透明** | **100% 原生透明** | 兼容 | 常被跨共享拦截 |
| **是否允许跨存储卷** | 原则允许（推荐同卷） | **严格限定同 `st_dev`** | 允许 | 允许 |
| **最佳适用场景** | 整目录长期实时共享 | 隐私目录精准挑单文件、PT 保种整理 | 独立备份 | 仅脚本内部 |

---

## 核心功能亮点

1. **仪表盘（Dashboard）**：按需读取纳管卷容量水位（`>= 90%` 高亮告警）、实时统计活跃 `Mounted (RO)` / 异常 `Warning: RW!` / `Unmounted` 挂载数、累计创建硬链接计数、开机自愈与关机卸载钩子体检、最近操作审计流。
2. **双栏硬链接工作室（Hard Link Studio）**：
   - 左栏单层按需懒加载目录树（**绝不后台轮询扫盘，保护机械硬盘休眠**），实时展示文件大小、`inode` 与可点击的 **`nlink > 1` 已共享徽章**；
   - 右栏提供目标共享预设、可视化目录浏览器、沙箱建子目录、实时 `st_dev` 同卷校验（跨卷自动拦截）；
   - 支持 **Dry-Run 预演预览**、可选 **`chmod a-w` 防误改保护**、冲突策略（`skip` / `rename` / `overwrite_same_inode`）与目录结构模式（`flat` / `preserve_tree`）。
3. **同源 Inode 追踪与安全解绑器（Inode Inspector）**：
   - 点击任意文件的 `nlink > 1` 徽章即可按需扫描同卷分身（`nlink == 1` 自动走零扫盘快路径）；
   - **自动跳过活跃只读 Bind Mount 子树**，防止把挂载视图误判为独立硬链接；
   - `SafeUnlink` 多重强校验：必须满足 `nlink >= 2`、非受保护主库根目录、非 Bind Mount 目录内、且实时 `inode` 未漂移，**杜绝误删最后一份数据**。
4. **只读 Bind Mount 管理器（Mount Manager）**：
   - **100% 兼容标准 `SRC|DST` 格式的 `mounts.conf`**（支持 `#DISABLED#` 无损开关与原子 LF 写回）；
   - 实时纯内存读取 `/proc/mounts`（支持八进制 `\040` 空格反转义、精确匹配 `ro` 避免 `errors=remount-ro` 误判）；
   - 异常 `remount,ro,bind` 失败时自动 `umount` 回滚，绝不遗留意外可写挂载。
5. **安全护栏与 SMB ABE 隐身向导**：
   - 首次启动强制设置管理员密码（**Argon2id** 哈希 + `HttpOnly` Cookie + 按 IP 登录失败 Lockout）；
   - 严格 **`realpath` 路径白名单沙箱**（拦截 `../`、前缀碰撞、Symlink 逃逸、空 Allowlist 默认 Fail-Closed）；
   - 隐私目录黑名单（整目录 Bind Mount 强拦截，单文件硬链接触发二次确认弹窗）；
   - 只读体检 `smb.conf` 的 `access based share enum = yes`（ABE）配置，提供可直接复制的安全 QTS 重启命令（含 stdio 重定向，避免 SSH 卡死）。
6. **极致轻量与零外部依赖**：Go 单二进制 `embed.FS` 内嵌全部静态资源，**0 外部 CDN**，断网局域网毫秒级秒开，支持暗/浅色主题与 **简体中文 / English** 一键切换。

---

## 快速部署（双形态并行）

### 方式一：Docker Compose（推荐免 `privileged` Host Helper 模式）

此模式下容器**无需 `privileged` 与 `SYS_ADMIN` 权限**：容器直接完成同卷 Hard Link 并原子维护 `mounts.conf`，由宿主机轻量的 [`scripts/zerolink-host-helper.sh`](./scripts/zerolink-host-helper.sh) 在宿主机 Mount Namespace 完成只读挂载。

```bash
# 1. 在数据卷准备持久化目录与配置文件
mkdir -p /share/CACHEDEV2_DATA/zerolink
cp configs/config.docker.example.json /share/CACHEDEV2_DATA/zerolink/config.json
cp configs/mounts.conf.example /share/CACHEDEV2_DATA/zerolink/mounts.conf
cp scripts/zerolink-host-helper.sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh
chmod +x /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh

# 2. 按需编辑 config.json 中的 allowlist_roots / target_presets，并启动容器
docker compose up -d

# 3. 在宿主机安装纯内存自愈巡检（crontab）与关机安全卸载钩子（/etc/rcK.d/K01*）
sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh install-hooks
```

浏览器打开 `http://<NAS-IP>:8780` 完成首次管理员密码初始化即可使用！

> **主流 NAS 数据卷路径对照表（适用于 Docker / 二进制通用部署）**：
>
> | NAS 品牌 / 系统 | 典型数据卷根路径（填入 `allowlist_roots` 与 Compose 挂载） | 推荐交付形态 |
> |---|---|---|
> | **QNAP（威联通 QTS / QuTS hero）** | `/share/CACHEDEV1_DATA`（DataVol1） | 原生 `.qpkg` 或 Docker Host Helper |
> | **Synology（群晖 DSM）** | `/volume1`（存储空间 1） | Docker（Host Helper / `rshared`） |
> | **fnOS（飞牛 NAS）** | `/vol1` | Docker（Host Helper / `rshared`） |
> | **UGREEN（绿联 UGOS Pro）** | `/volume1` | Docker（Host Helper / `rshared`） |
> | **TrueNAS Scale / Unraid / 通用 Linux** | `/mnt/<pool>` 或 `/mnt/user` | Docker 或 独立 Linux 二进制 |
>
> **国内 / 受限网络镜像拉取提示**：
> - 如直连 GHCR（`ghcr.io/hxhxxyxh/zerolink-nas:latest`）较慢，可直接在本地或开发机 `docker build` 构建后通过离线归档导入 NAS：
>   ```bash
>   docker save ghcr.io/hxhxxyxh/zerolink-nas:latest -o zerolink-nas.tar
>   # 上传至 NAS 后导入：
>   docker load -i zerolink-nas.tar
>   ```
> - 如需尝试在容器内直接执行 `mount --bind`（无需 Host Helper），请参考 [`docker-compose.rshared.yml`](./docker-compose.rshared.yml)（需宿主机 Docker 支持 `rshared` 传播）。

---

### 方式二：原生 QNAP `.qpkg` 安装包（零容器依赖 · 原生宿主机模式）

适合不想依赖 Container Station 的威联通用户：

1. 前往 GitHub **Releases** 下载对应 CPU 架构的 `.qpkg` 安装包：
   - Intel / AMD x86_64 机型：`ZeroLinkNAS_<version>_x86_64.qpkg`
   - ARM64 机型：`ZeroLinkNAS_<version>_arm_64.qpkg`
2. 打开 QTS **App Center → 手动安装（Install Manually）** 上传 `.qpkg` 安装。
3. 安装完成后桌面上会出现 **ZeroLink-NAS** 图标，服务默认监听 `8780` 端口并以 `native` 模式直接运行在宿主机 Mount Namespace。
4. 配置文件位于安装目录 `data/config.json` 与 `data/mounts.conf`（支持直接指向你现有的 `mounts.conf` 平滑接管！）。

---

### 方式三：从源码编译与本地运行

```bash
# 运行全部单元测试与静态检查
go vet ./...
go test -v -count=1 ./...

# 编译单二进制（内嵌全部 Web UI 静态资源）
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/zerolink ./cmd/zerolink

# 启动服务
./bin/zerolink serve --config ./configs/config.example.json
```

---

## QNAP QTS 工程避坑与设计准则

- **严格保护机械硬盘休眠**：后端无任何后台定时器遍历数据卷。自愈巡检（`zerolink mount-ensure` 或 `zerolink-host-helper.sh ensure`）仅读取纯内存 `/proc/mounts`；全部规则健康时执行 **0 次磁盘操作**。目录列表与 Inode 反查仅在用户主动点击时按需执行。
- **不触碰 `autorun.sh`**：避免触发 QNAP Security Center 安全告警，改用标准 `/etc/config/crontab` + `/etc/rcK.d/K01zerolink_bind_umount` 实现开机自愈与关机前优先卸载（防止卷卸载 `target is busy`）。
- **兼容 BusyBox 精简工具链**：核心服务端为 `CGO_ENABLED=0` 静态 Go 二进制，伴随脚本严格遵循 POSIX `/bin/sh` + 标准 `awk`/`sed`，不依赖 GNU 扩展参数。
- **安全重启 SMB**：QTS `/etc/init.d/smb.sh` 不支持 `reload` 且远程重启时子进程易继承 SSH stdio 导致卡死；界面内置的建议命令已自带备份、语法校验与 `>/dev/null 2>&1 </dev/null` 重定向。

---

## 参与贡献与安全反馈

- 遇到 QTS 机型兼容问题或功能建议，欢迎直接提交 [GitHub Issue](./.github/ISSUE_TEMPLATE/bug_report.yml)；
- 贡献代码规范请查看 [CONTRIBUTING.md](./CONTRIBUTING.md)；
- 安全漏洞披露请查看 [SECURITY.md](./SECURITY.md)。

## License

[MIT License](./LICENSE)
