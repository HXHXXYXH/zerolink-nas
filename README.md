# ZeroLink-NAS

[简体中文](./README.md) | [English](./README_EN.md)

[![CI](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml)
[![Release](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/release.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](./LICENSE)

给 NAS 用的零空间只读文件分享工具。主要针对威联通（QNAP QTS）做了适配，也支持群晖、飞牛 fnOS、绿联、TrueNAS、Unraid 和普通 Linux。

<img src="./docs/screenshots/01-dashboard.png" alt="总览面板" width="94%" />

---

## 为什么写这个工具

用 NAS 时经常会遇到一个很具体的问题：电影、学习资料、软件和个人照片都放在同一个主目录里。

- 想让客厅电视看电影、让家人用共享账号看学习资料和软件；
- 又不想把几 TB 的文件复制一份占双倍空间；
- 更不想让家人或电视账号看到个人照片，或者手滑把原文件删掉、改坏；
- 玩 PT 保种时，想在不破坏原保种目录的情况下整理媒体库。

以前只能连 SSH 手敲 `ln` 和 `mount --bind`，还要自己维护开机脚本和关机卸载，时间久了很容易忘，也不知道某个文件到底分享到了哪些目录。这个工具把这两件事做成了一个本地网页，平时点点鼠标就能管理，不连外网，后台也不定时扫盘（不影响机械硬盘休眠）。

两种分享方式的区别很简单：

- **整文件夹只读共享**（底层是只读挂载）：把主库里的整个目录（比如电影、课程）映射到目标共享文件夹。不占额外空间，主库新增文件后对面立刻能看到，系统底层限制为只读，删不掉也改不动。
- **单文件分享**（底层是同盘硬链接）：从某个目录（比如隐私相册）里挑一两个文件零空间分享出去，或者整理 PT 单片。删掉分享出来的副本不会伤到原件，但要求源目录和目标目录在同一块硬盘分区里。

---

## 界面截图

<table>
  <tr>
    <td width="50%">
      <strong>单文件分享（同分区检查 + 预览结果）</strong><br />
      <img src="./docs/screenshots/02-hardlink-studio.png" alt="单文件分享" />
    </td>
    <td width="50%">
      <strong>分身查找与取消（保留至少 1 份原件）</strong><br />
      <img src="./docs/screenshots/03-inode-inspector.png" alt="分身查找与取消" />
    </td>
  </tr>
  <tr>
    <td width="50%">
      <strong>整文件夹只读共享与开机/关机脚本检查</strong><br />
      <img src="./docs/screenshots/04-mount-manager.png" alt="整文件夹只读共享" />
    </td>
    <td width="50%">
      <strong>目录范围限制、局域网隐藏检查与操作记录</strong><br />
      <img src="./docs/screenshots/05-security-smb-abe.png" alt="安全与操作记录" />
    </td>
  </tr>
</table>

<details>
<summary>查看浅色主题 / 英文界面截图</summary>
<br />
<img src="./docs/screenshots/06-light-theme-en.png" alt="浅色英文界面" width="94%" />
</details>

---

## 安装与试用

### 1. 先在自己电脑上试玩（不碰真实文件）

不想直接往主力 NAS 上装，可以先下便携体验包在电脑上跑起来看看。它会在解压后的文件夹里建一个独立的模拟目录，不会碰你电脑或 NAS 上的真实文件。

到 [Releases 页面](https://github.com/HXHXXYXH/zerolink-nas/releases) 下载对应系统的包：
- **Windows**：`ZeroLink-NAS_<版本>_Portable_Demo_Windows_amd64.zip`，解压后双击 `Start_Demo_双击启动体验.bat`
- **macOS (Apple Silicon)**：`ZeroLink-NAS_<版本>_Portable_Demo_macOS_arm64.tar.gz`，解压后双击 `Start_Demo.command`
- **Linux**：`ZeroLink-NAS_<版本>_Portable_Demo_Linux_amd64.tar.gz`，终端运行 `./start-demo.sh`

启动后浏览器会自动打开 `http://127.0.0.1:8780`，体验账号如下：
- 用户名：`admin`
- 密码：`123`

（注：只有本地体验模式默认用 `123` 方便试玩；正式装到 NAS 上时，首次打开网页会要求自己设置至少 8 位的登录密码。）

---

### 2. 一键安装到 NAS（威联通 / 群晖 / 飞牛 / 绿联 / Linux）

SSH 登录 NAS 后运行：

```bash
curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh
```

脚本会自动判断系统和硬盘主路径（如威联通 `/share/CACHEDEV1_DATA`、群晖 `/volume1`、飞牛 `/vol1`），检测到 Docker 就用 Docker 跑，没装 Docker 就下静态二进制。装完后浏览器打开 `http://<NAS的IP>:8780` 即可。

几个常用参数：
- 指定目录和端口：
  ```bash
  curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh -s -- --mode docker --volume /volume1 --port 8780
  ```
- 不装 Docker，直接下 Linux 单文件版：
  ```bash
  curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh -s -- --mode binary
  ```
- Docker 模式下，如果想让「整文件夹只读共享」在重启后自动恢复、关机前安全卸载，运行一次：
  ```bash
  sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh install-hooks
  ```

---

### 3. 不熟命令？把这段话发给 AI 帮你写配置

如果你不太会找硬盘路径或改 `docker-compose.yml`，把下面方括号里的内容改成你自己的情况，发给平时用的 AI（如 DeepSeek、豆包、ChatGPT、Claude 等）即可：

```text
我想在自己的 NAS 上装 ZeroLink-NAS（仓库：https://github.com/HXHXXYXH/zerolink-nas），
我不太懂 Linux 命令行，请用大白话一步步教我安装和配置。

我的情况：
1. NAS 品牌和系统：[比如：威联通 QTS / 群晖 / 飞牛 fnOS / 绿联]
2. 文件大概怎么放的：[比如：都在主文件夹里，里面有电影、课程、软件、个人照片]
3. 想要的效果：[比如：电视只能看电影；家人能看课程和软件，但看不到个人照片，也不能删改原件]
4. 连 GitHub 方便吗：[可以直接拉取 / 经常连不上，需要离线导入办法]

请帮我：
1) 告诉我怎么查清楚 NAS 的硬盘路径；
2) 按仓库里的模板生成 config.json、mounts.conf 和 docker-compose.yml；
3) 给出逐步执行的命令（威联通不要改 autorun.sh，重启 SMB 记得加重定向防止 SSH 卡住）。
```

---

### 4. 威联通原生 `.qpkg` 安装包（不用装 Docker）

`.qpkg` 仅限威联通 QTS / QuTS hero 使用：
1. 去 [Releases 页面](https://github.com/HXHXXYXH/zerolink-nas/releases) 下载对应架构的包（大部分 Intel/AMD 机型选 `x86_64.qpkg`，ARM 机型选 `arm_64.qpkg`）；
2. 在威联通 **App Center → 手动安装** 里上传安装；
3. 安装后桌面上会有图标，默认端口 `8780`，直接以本机直连模式运行，不需要 Container Station。

---

### 5. 手动 Docker Compose 与常见 NAS 路径

<details>
<summary>展开查看主流 NAS 路径表、手动 Compose 和离线导入方法</summary>

#### 常见 NAS 数据卷根路径

| NAS 系统 | 常见路径 | 说明 |
|---|---|---|
| 威联通 QTS / QuTS hero | `/share/CACHEDEV1_DATA` | 可用 `.qpkg` 或 Docker |
| 群晖 DSM | `/volume1` | 推荐 Docker |
| 飞牛 fnOS | `/vol1` | 推荐 Docker |
| 绿联 UGOS Pro | `/volume1` | 推荐 Docker |
| TrueNAS / Unraid / Linux | `/mnt/<pool>` 或 `/mnt/user` | Docker 或单二进制 |

#### 默认 Docker Compose（不需要特权容器）

仓库里的 [`docker-compose.yml`](./docker-compose.yml) 不开 `privileged`，容器只负责网页操作、同盘硬链接和保存 `mounts.conf`，宿主机挂载由轻量的 [`scripts/zerolink-host-helper.sh`](./scripts/zerolink-host-helper.sh) 处理。如果想在容器内直接穿透挂载，可参考 [`docker-compose.rshared.yml`](./docker-compose.rshared.yml)。

#### 连不上 GHCR 时离线导入镜像

```bash
# 在能连外网的电脑上拉取并打包
docker pull ghcr.io/hxhxxyxh/zerolink-nas:latest
docker save ghcr.io/hxhxxyxh/zerolink-nas:latest -o zerolink-nas.tar

# 传到 NAS 后导入
docker load -i zerolink-nas.tar
```

</details>

---

## 名词对照（给不熟 Linux 的朋友）

<details>
<summary>展开查看几个常见词的大白话解释</summary>

- **硬链接（Hard Link）**：给同一个硬盘文件在另一个目录多挂一个入口，不额外占空间。删掉其中一个入口，原文件还在。前提是两边必须在同一块硬盘分区里。
- **只读挂载（Read-Only Bind Mount）**：把整个文件夹实时映射到另一个位置，并且由系统锁死为只读。原目录新增文件后那边立刻同步，但对面删不掉也改不了。
- **文件编号（Inode）**：系统给每份真实数据的编号。两个路径的分区号和文件编号相同，就说明它们共用同一份硬盘空间。
- **份数（nlink）**：这份数据当前有几个硬链接入口。等于 `1` 说明只剩原件自己，程序会禁止删除，防止删丢数据。
- **SMB ABE**：局域网共享的按权限隐藏功能。开启后，没权限的用户连进来时连私人共享文件夹的名字都看不到。
- **不唤醒硬盘**：后台不会定时去遍历你的数据盘。重启自恢复只读内存里的 `/proc/mounts`，目录和分身查找只有在网页里手动点开时才执行。

</details>

---

## 从源码编译

```bash
go vet ./...
go test -v -count=1 ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/zerolink ./cmd/zerolink

# 直接在本机跑体验模式
./bin/zerolink demo --port 8780
```

## 反馈问题

使用中遇到报错或机型兼容问题，可以直接提 [Issue](https://github.com/HXHXXYXH/zerolink-nas/issues/new/choose)，写清楚 NAS 型号、部署方式和现象就行。安全相关问题请看 [SECURITY.md](./SECURITY.md)。

## 开源协议（GNU AGPL-3.0）

本项目采用 **[GNU AGPL-3.0](./LICENSE)** 协议，并附带 [NOTICE](./NOTICE) 归属声明：
- **个人和家庭自用**：完全免费，按需部署即可。
- **二次分发与商业使用**：任何公司、厂商或第三方若修改、集成、再分发本项目代码，或将其部署为对外提供的网络/云端服务，**必须保留原作者来源与版权声明，并同样以 AGPL-3.0 协议公开全部修改后的源代码**。
