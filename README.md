<div align="center">

# ZeroLink-NAS

**零额外物理存储的 NAS 硬链接（Hard Link）与内核级只读 Bind Mount 图形化管理工具**

专为 **QNAP（威联通）QTS** 深度优化，同时兼容 **群晖 / 飞牛 fnOS / 绿联 / TrueNAS / Unraid / 通用 Linux NAS**
**~8 MB 单二进制** · **100% 离线零 CDN** · **不唤醒休眠硬盘** · **支持免安装便携试玩**

[简体中文](./README.md) | [English](./README_EN.md)

[![CI](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml)
[![Release](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/release.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-38bdf8.svg)](./LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8.svg)](https://go.dev/)
[![Docker Multi-Arch](https://img.shields.io/badge/Docker-amd64%20%7C%20arm64-2496ED.svg)](https://github.com/HXHXXYXH/zerolink-nas/pkgs/container/zerolink-nas)
[![QNAP QPKG](https://img.shields.io/badge/QNAP-Native%20.qpkg-10b981.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)

<br />

<img src="./docs/screenshots/01-dashboard.png" alt="ZeroLink-NAS Dashboard" width="96%" />

</div>

---

## 一句话看懂它解决什么问题

你的 NAS 里有一份主库（电影、剧集、学习资料、软件、个人照片、敏感凭证）：
- 想让 **家人共享账号** 或 **客厅智能电视 / Emby / Jellyfin** 直接看里面的影视和资料；
- 但 **绝不想复制一份占双倍 TB 空间**、**绝不能让他们误删改原件**、**绝不能让他们看到个人照片与隐私文件**；
- 或者玩 **PT 保种**，需要在不破坏原保种目录的前提下，0 空间整理刮削媒体库。

**ZeroLink-NAS** 用一个清爽的离线 Web 控制台统一管理两大 Linux 底层零占用引擎：
- **Engine A（内核级只读 Bind Mount）**：整目录实时同步映射，新增电影/课程秒同步，内核级 `EROFS` 禁止删改；
- **Engine B（同卷 POSIX Hard Link）**：精准挑单文件或子目录 0 字节硬链接，支持 `Dry-Run` 预演、同源 `inode` 全卷反查与强校验安全解绑。

---

## 实机界面预览（100% 离线零 CDN · 暗/浅双色 · 中英双语）

<table>
  <tr>
    <td width="50%">
      <strong>双栏硬链接工作室（同卷 st_dev 校验 + Dry-Run 预演）</strong><br />
      <img src="./docs/screenshots/02-hardlink-studio.png" alt="Hard Link Studio" />
    </td>
    <td width="50%">
      <strong>同源 Inode 追踪与安全解绑（保护主库 + nlink &gt;= 2 护栏）</strong><br />
      <img src="./docs/screenshots/03-inode-inspector.png" alt="Inode Inspector" />
    </td>
  </tr>
  <tr>
    <td width="50%">
      <strong>内核只读 Bind Mount 管理与 QTS 自愈/关机钩子体检</strong><br />
      <img src="./docs/screenshots/04-mount-manager.png" alt="Bind Mount Manager" />
    </td>
    <td width="50%">
      <strong>安全护栏、SMB ABE 隐身隔离体检与安全重启命令</strong><br />
      <img src="./docs/screenshots/05-security-smb-abe.png" alt="Security and SMB ABE" />
    </td>
  </tr>
</table>

<details>
<summary>点击查看浅色主题 + English 双语界面预览</summary>
<br />
<img src="./docs/screenshots/06-light-theme-en.png" alt="Light Theme English Dashboard" width="96%" />
</details>

---

## 极速上手：4 种零门槛使用与安装方式（按推荐顺序）

| 适合人群 | 推荐方式 | 耗时 | 是否触碰真实 NAS 数据 |
|---|---|---|---|
| **先看效果再决定是否部署** | **方式 0：便携体验测试包（Portable Demo）** | 10 秒 | **否（100% 独立沙箱）** |
| **所有 Linux NAS（威联通/群晖/飞牛/绿联/TrueNAS）** | **方式 1：1 条命令一键自动安装** | 1 分钟 | 是（仅操作白名单目录） |
| **不想研究配置路径与命令的新手** | **方式 2：复制 AI 安装提示词（AI 帮你生成全套配置）** | 1 分钟 | 按你确认后执行 |
| **威联通用户（免装 Docker / Container Station）** | **方式 3：原生 `.qpkg` 安装包** | 1 分钟 | 是（宿主机原生运行） |

---

### 方式 0：免安装便携体验测试包（强烈推荐先试玩！）

不敢直接往主力 NAS 上装？可以先在自己的 **Windows / macOS / Linux 电脑** 上 10 秒体验真实硬链接、`Dry-Run`、`Inode` 反查、隐私黑名单二次确认和只读挂载管理——**100% 运行在独立演示沙箱里，绝不碰你电脑或 NAS 的任何真实文件**！

1. 前往 [**Releases 页面**](https://github.com/HXHXXYXH/zerolink-nas/releases) 下载对应系统的便携体验包：
   - **Windows 电脑**：`ZeroLink-NAS_<version>_Portable_Demo_Windows_amd64.zip` → 解压后双击 **`Start_Demo_双击启动体验.bat`**
   - **macOS (Apple Silicon)**：`ZeroLink-NAS_<version>_Portable_Demo_macOS_arm64.tar.gz` → 解压后双击 **`Start_Demo.command`**
   - **Linux 电脑 / 测试机**：`ZeroLink-NAS_<version>_Portable_Demo_Linux_amd64.tar.gz` → 运行 `./start-demo.sh`
2. 浏览器会自动打开 `http://127.0.0.1:8780`，输入预设体验账号即可畅玩：
   - 账号：`admin`
   - 密码：`ZeroLinkDemo2026`
3. 想直接在 Linux 终端里一行启动便携 Demo？也可以直接执行：
   ```bash
   curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh -s -- --mode demo
   ```

---

### 方式 1：1 条命令一键安装（自动识别主流 NAS）

SSH 登录你的 NAS，直接复制执行下面这一行命令即可：

```bash
curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh
```

脚本会自动完成以下工作（全 POSIX `/bin/sh`，兼容 QTS BusyBox）：
1. 自动识别你的 NAS 品牌与数据卷路径（威联通 `/share/CACHEDEV1_DATA`、群晖 `/volume1`、飞牛 `/vol1`、绿联 `/volume1`、TrueNAS/Linux `/mnt`）与 CPU 架构（`amd64` / `arm64`）；
2. 自动检测 Docker（包含威联通 Container Station 路径），生成免 `privileged` 的高安全 `docker-compose.yml`、`config.json`、`mounts.conf` 并下载宿主机伴随脚本 `zerolink-host-helper.sh`；
3. 自动拉起服务，浏览器打开 **`http://<你的NAS内网IP>:8780`** 设置管理员密码即可使用！

> **常用可选参数**：
> - 指定数据卷根目录与端口：
>   ```bash
>   curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh -s -- --mode docker --volume /volume1 --port 8780
>   ```
> - 机器没装 Docker，直接装独立静态二进制：
>   ```bash
>   curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh -s -- --mode binary
>   ```
> - 启用宿主机只读 Bind Mount 开机自愈与关机安全卸载（免 `privileged` 容器核心伴随命令）：
>   ```bash
>   sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh install-hooks
>   ```

---

### 方式 2：AI 辅助一键部署提示词（复制给任意 AI 助手即可手把手装好）

如果你不熟悉 Linux 路径、SSH 或 Docker Compose，直接把下方提示词里的 **`[方括号]`** 改成你自己的情况，整段发给 **Antigravity / ChatGPT / Claude / DeepSeek / 豆包 / 通义千问** 即可让 AI 帮你生成 100% 贴合你机器的配置与检查命令：

```text
请帮我部署开源项目 ZeroLink-NAS（仓库地址：https://github.com/HXHXXYXH/zerolink-nas）。
以下是我的 NAS 环境与共享需求：
1. NAS 品牌与系统：[例如：威联通 QTS 5.2 / 群晖 DSM 7.2 / 飞牛 fnOS / 绿联 UGOS Pro / 通用 Linux]
2. CPU 架构：[例如：x86_64 (Intel/AMD) 或 arm64]
3. 期望部署方式：[例如：Docker Compose 免特权 Host Helper 模式 / 威联通原生 .qpkg / 独立二进制]
4. 我的主数据卷根路径：[例如：/share/CACHEDEV1_DATA 或 /volume1 或 /vol1]
5. 我的主库源目录（禁止被误删）：[例如：/share/CACHEDEV1_DATA/MainLibrary]
6. 想整目录只读共享出去的子目录：[例如：Movies -> MediaTV/Movies，Courses -> Shared/Courses]
7. 必须严格隔离、禁止挂载出去的隐私目录：[例如：个人照片、敏感凭证、Private]
8. 我的网络情况：[能否直连 GitHub / GHCR，还是需要本地构建或离线 docker save/load]

请你：
1) 严格遵循 ZeroLink-NAS 的配置格式（configs/config.docker.example.json 与 SRC|DST 格式的 mounts.conf），为我生成可直接复制使用的 config.json、mounts.conf 和 docker-compose.yml；
2) 给出逐步执行命令（如果是 QNAP QTS，请注意不要修改 autorun.sh，重启 SMB 用 `sh /etc/init.d/smb.sh restart >/dev/null 2>&1 </dev/null`）；
3) 提醒我首次打开 Web UI（默认端口 8780）后的验收步骤，先用 Dry-Run 预演再正式创建硬链接。
```

---

### 方式 3：威联通原生 `.qpkg` 安装包（零 Docker 依赖 · 桌面自带图标）

> 注：`.qpkg` 为威联通 QTS / QuTS hero 专属格式；群晖、飞牛、绿联等其他 NAS 请使用上方「方式 1：一键安装」或 Docker Compose。

1. 前往 [**GitHub Releases**](https://github.com/HXHXXYXH/zerolink-nas/releases) 下载对应架构的 `.qpkg`：
   - Intel / AMD 机型：`ZeroLinkNAS_<version>_x86_64.qpkg`
   - ARM64 机型：`ZeroLinkNAS_<version>_arm_64.qpkg`
2. 打开威联通 **App Center → 右上角「手动安装」** 上传 `.qpkg` 完成安装。
3. 安装后桌面会出现 **ZeroLink-NAS** 应用图标（端口 `8780`），默认以 `native` 模式直跑宿主机 Mount Namespace，无需 Container Station。
4. 配置文件位于安装目录 `data/config.json` 与 `data/mounts.conf`（支持直接修改 `mounts_conf_path` 平滑接管你现有的 `SRC|DST` 挂载表）。

---

### 方式 4：手动 Docker Compose & 离线镜像导入

<details>
<summary>点击展开手动 Docker Compose 配置、主流 NAS 卷路径表与国内离线导入命令</summary>

#### 主流 NAS 数据卷路径对照表

| NAS 品牌 / 系统 | 典型数据卷根路径（填入 `allowlist_roots` 与 Compose 挂载） | 推荐交付形态 |
|---|---|---|
| **QNAP（威联通 QTS / QuTS hero）** | `/share/CACHEDEV1_DATA`（DataVol1） | 原生 `.qpkg` 或 Docker Host Helper |
| **Synology（群晖 DSM）** | `/volume1`（存储空间 1） | Docker（Host Helper / `rshared`） |
| **fnOS（飞牛 NAS）** | `/vol1` | Docker（Host Helper / `rshared`） |
| **UGREEN（绿联 UGOS Pro）** | `/volume1` | Docker（Host Helper / `rshared`） |
| **TrueNAS Scale / Unraid / 通用 Linux** | `/mnt/<pool>` 或 `/mnt/user` | Docker 或 独立 Linux 二进制 |

#### 手动 Docker Compose（推荐免 `privileged` Host Helper 模式）

```bash
mkdir -p /share/CACHEDEV2_DATA/zerolink
cp configs/config.docker.example.json /share/CACHEDEV2_DATA/zerolink/config.json
cp configs/mounts.conf.example /share/CACHEDEV2_DATA/zerolink/mounts.conf
cp scripts/zerolink-host-helper.sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh
chmod +x /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh

docker compose up -d
sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh install-hooks
```

如需尝试容器内直接穿透宿主机挂载（免 Host Helper），请参考 [`docker-compose.rshared.yml`](./docker-compose.rshared.yml)。

#### 国内 / 受限网络离线镜像导入

```bash
# 在可联网机器拉取或构建并打包
docker pull ghcr.io/hxhxxyxh/zerolink-nas:latest
docker save ghcr.io/hxhxxyxh/zerolink-nas:latest -o zerolink-nas.tar

# 上传至 NAS 后导入
docker load -i zerolink-nas.tar
```

</details>

---

## 双引擎技术架构与边界对比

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

| 维度 | Engine A：只读 Bind Mount | Engine B：硬链接（Hard Link） | 普通复制（Copy） | 软链接（Symlink） |
|---|---|---|---|---|
| **额外物理存储占用** | **0 字节** | **0 字节** | 100%（翻倍） | 极小 |
| **源目录新增文件自动同步** | **秒级实时同步** | 仅对链接瞬间已有文件生效 | 不同步 | 同步 |
| **防目标用户误删源文件** | **VFS 内核级 `EROFS` 强拦截** | **删除链接仅 `nlink - 1`，原件无损** | 独立 | 易因权限误删 |
| **防目标用户原地改坏源文件** | **内核级禁止写入** | 共用物理块（配合目标共享 RO 或可选 `chmod a-w`） | 独立 | 同源文件 |
| **SMB / File Station / TV 兼容** | **100% 原生透明** | **100% 原生透明** | 兼容 | 常被跨共享拦截 |
| **是否允许跨存储卷** | 原则允许（推荐同卷） | **严格限定同 `st_dev`** | 允许 | 允许 |

---

## 核心安全与 QTS 避坑设计

- **严格保护机械硬盘休眠**：后端无任何后台定时器扫盘。自愈守护仅读取纯内存 `/proc/mounts`（精确匹配 `ro` 标志，不被 `errors=remount-ro` 误导），所有目录树与 `inode` 反查仅在点击界面时按需触发。
- **不触碰 `autorun.sh`**：使用 `/etc/config/crontab` + `/etc/rcK.d/K01zerolink_bind_umount`，规避威联通 Security Center 告警并防止关机卷卸载 `target is busy`。
- **多重防误删与路径沙箱**：
  - 首次启动强制设置 **Argon2id** 密码 + `HttpOnly` Cookie + IP 登录失败锁定；
  - 严格 `realpath` 路径白名单沙箱（拦截 `../`、兄弟前缀碰撞、Symlink 逃逸、空 Allowlist 默认 Fail-Closed）；
  - `SafeUnlink` 强制校验 `nlink >= 2`、主库保护根目录与 Bind Mount 子树排除，杜绝误删最后一份物理数据。

---

## 从源码构建

```bash
go vet ./...
go test -v -count=1 ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/zerolink ./cmd/zerolink

# 启动便携体验模式（无需手动写配置）
./bin/zerolink demo --port 8780
```

## 参与贡献与安全反馈

- 遇到任何 NAS 机型适配问题或有新想法，欢迎直接提交 [**GitHub Issue**](https://github.com/HXHXXYXH/zerolink-nas/issues/new/choose)；
- 开发与提交流程请参考 [CONTRIBUTING.md](./CONTRIBUTING.md)；
- 安全漏洞披露请参考 [SECURITY.md](./SECURITY.md)。

## License

[MIT License](./LICENSE)
