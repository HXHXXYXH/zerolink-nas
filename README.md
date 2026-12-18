<div align="center">

# ZeroLink-NAS

**给 NAS 用的「不占双倍硬盘空间的只读文件分享器」**

同一部 40GB 的电影，电视能看、家人能看、自己能看——**硬盘只占 1 份空间，谁都删不坏原件，私人照片彻底藏得严严实实**！

专为 **威联通（QNAP）** 深度优化，同时支持 **群晖 / 飞牛 fnOS / 绿联 / TrueNAS / Unraid / 通用 Linux NAS**
**~8 MB 轻量网页面板** · **断网局域网秒开** · **平时不打扰硬盘休眠** · **支持 Windows/Mac 电脑 10 秒零风险试玩**

[简体中文](./README.md) | [English](./README_EN.md)

[![CI](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml)
[![Release](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/release.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-38bdf8.svg)](./LICENSE)
[![Docker Multi-Arch](https://img.shields.io/badge/Docker-amd64%20%7C%20arm64-2496ED.svg)](https://github.com/HXHXXYXH/zerolink-nas/pkgs/container/zerolink-nas)
[![QNAP QPKG](https://img.shields.io/badge/QNAP-威联通原生安装包-10b981.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)

<br />

<img src="./docs/screenshots/01-dashboard.png" alt="ZeroLink-NAS 总览面板" width="96%" />

</div>

---

## 一分钟听懂：这工具到底能帮你干嘛？

假设你的 NAS 里有一个主力文件夹，里面什么都放：电影、剧集、学习课程、软件安装包，还有**个人照片、家庭证件照、工作机密**。

平时最头疼的三件事：
1. **想给家人看资料、给客厅电视看电影，但怕他们手滑误删或改坏原文件**；
2. **如果复制一份放到“电视共享”里，4TB 电影直接变 8TB，硬盘瞬间爆满**；
3. **只想把隐私文件夹里的某 1 张合照或某 1 个文档分享出去，不想把整个私人相册暴露出去**（以及玩 PT 保种时，不想破坏原下载文件夹又想整理漂亮海报墙）。

**ZeroLink-NAS** 用一个像网盘一样点点鼠标就能用的网页界面，提供了两种**「额外占 0 字节空间」**的分享方式：

| 场景 | 你在界面里用哪个功能？ | 生活化比喻（秒懂） | 效果 |
|---|---|---|---|
| **整目录长期分享**<br/>（如电影库、课程库、软件库） | **整文件夹只读共享**<br/>*(专业名：只读 Bind Mount)* | 给房间装一面**单向防弹玻璃窗**：你往主库放新电影，电视立刻能看，但对面连碰都碰不到原件 | 占 **0 空间** · 新文件秒同步 · 绝对删不坏 |
| **精准挑几个单文件分享**<br/>（如从隐私相册挑 1 张照片、PT 单片整理） | **单文件零空间分享**<br/>*(专业名：硬链接 Hard Link)* | 给同一本书在两个书架各贴一张**直达门牌**：对面删掉门牌，原书毫发无损，随时能查书在哪几个书架有门牌 | 占 **0 空间** · 精准挑文件 · 删分身不伤原件 |

---

## 实机界面一览（大白话界面 · 暗/浅双色 · 断网秒开）

<table>
  <tr>
    <td width="50%">
      <strong>单文件零空间分享（自动核对同一块硬盘 + 先预演不动硬盘）</strong><br />
      <img src="./docs/screenshots/02-hardlink-studio.png" alt="单文件零空间分享" />
    </td>
    <td width="50%">
      <strong>分身查找与安全取消（主库原件自动加锁，绝不会误删最后一份）</strong><br />
      <img src="./docs/screenshots/03-inode-inspector.png" alt="分身查找与安全取消" />
    </td>
  </tr>
  <tr>
    <td width="50%">
      <strong>整文件夹实时只读共享（开关一键控制 + 风险红灯提醒）</strong><br />
      <img src="./docs/screenshots/04-mount-manager.png" alt="整文件夹实时只读共享" />
    </td>
    <td width="50%">
      <strong>安全保护、局域网“隐身隔离”体检与全部操作记录</strong><br />
      <img src="./docs/screenshots/05-security-smb-abe.png" alt="安全保护与操作记录" />
    </td>
  </tr>
</table>

<details>
<summary>点击查看浅色主题 + English 英文界面预览</summary>
<br />
<img src="./docs/screenshots/06-light-theme-en.png" alt="浅色英文总览面板" width="96%" />
</details>

---

## 新手怎么上手？4 种零门槛方式任选其一

| 你现在的想法 | 直接选这种方式 | 预计耗时 |
|---|---|---|
| **我有点怕搞坏 NAS，想先在电脑上点着玩玩看** | 👉 **方式 0：电脑便携体验包**（100% 模拟环境，不碰你任何真实文件） | 10 秒 |
| **我完全看不懂代码和路径，想让 AI 手把手带我装** | 👉 **方式 1：复制 AI 辅助安装提示词**（发给豆包/DeepSeek/ChatGPT 照抄就行） | 1 分钟 |
| **我能连上 NAS 命令行，想一条命令自动装好** | 👉 **方式 2：一行命令全自动安装**（自动识别威联通/群晖/飞牛/绿联） | 1 分钟 |
| **我是威联通 NAS，不想折腾 Docker，想像装 App 一样上传安装** | 👉 **方式 3：威联通原生 `.qpkg` 安装包**（直接进 App Center 点上传） | 1 分钟 |

---

### 方式 0：先试玩再决定！电脑 10 秒免安装便携体验包（0 风险）

不用连 NAS、不用装任何环境，下载解压就能在自己电脑上体验全部真实功能（所有演示文件都在它自带的小沙箱文件夹里，**绝不会动你电脑或 NAS 的任何真实文件**）：

1. 点进 [**Releases 下载页**](https://github.com/HXHXXYXH/zerolink-nas/releases)，下载对应你电脑的体验包：
   - **Windows 电脑**：下载 `ZeroLink-NAS_<版本号>_Portable_Demo_Windows_amd64.zip` → 解压 → 双击 **`Start_Demo_双击启动体验.bat`**
   - **苹果 Mac（M1/M2/M3/M4 芯片）**：下载 `ZeroLink-NAS_<版本号>_Portable_Demo_macOS_arm64.tar.gz` → 解压 → 双击 **`Start_Demo.command`**
   - **Linux 电脑**：下载 `ZeroLink-NAS_<版本号>_Portable_Demo_Linux_amd64.tar.gz` → 运行 `./start-demo.sh`
2. 浏览器会自动弹开 `http://127.0.0.1:8780`，直接用预设体验账号登录就能随便点着试：
   - 用户名：`admin`
   - 密码：`ZeroLinkDemo2026`

---

### 方式 1：小白最省心——复制这段话发给 AI，让 AI 手把手帮你装好

把下面方括号 **`[ ]`** 里的内容换成你自己的大白话，整段发给 **Antigravity / 豆包 / DeepSeek / ChatGPT / Claude / 通义千问**，AI 会根据你家 NAS 的实际情况，直接给你生成好全套配置文件和每一步怎么点：

```text
我想在自己的 NAS 上安装开源工具 ZeroLink-NAS（网址：https://github.com/HXHXXYXH/zerolink-nas），
我不太懂技术术语，请你全程用大白话、分步骤手把手教我完成安装和配置。

我的情况如下：
1. 我家 NAS 的品牌和型号：[例如：威联通 / 群晖 / 飞牛 fnOS / 绿联 / 极空间]
2. 我大概怎么存文件：[例如：主文件夹叫“我的资料”，里面有 电影、学习、软件、个人照片]
3. 我想分享给谁看：[例如：客厅电视只能看“电影”；家人账号可以看“学习和软件”，但绝对不能看到“个人照片”，也不能删改我的原文件]
4. 我希望的安装方式：[如果你不懂怎么选，直接写：请你帮我挑最简单稳妥的方式]
5. 我平时连 GitHub 顺不顺畅：[顺畅 / 经常打不开，需要离线或国内镜像方案]

请你：
1) 先告诉我怎么确认我的硬盘路径叫什么；
2) 直接帮我写好可以复制粘贴的配置文件（config.json、mounts.conf 和 docker-compose.yml），每行加一句大白话注释；
3) 给出一步一步的执行命令（如果是威联通，不要修改 autorun.sh，重启共享服务时要加防终端卡死的重定向）；
4) 装好后教我怎么先点“先预演看看效果（不动硬盘）”确认安全后再正式使用。
```

---

### 方式 2：1 条命令全自动安装（威联通 / 群晖 / 飞牛 / 绿联 / Linux 通用）

如果你能用 SSH 登录到 NAS，直接粘贴运行下面这一行命令即可：

```bash
curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh
```

它会自动认出你的 NAS 品牌、硬盘主路径和 Docker，生成好高安全配置并把网页控制台跑起来。装完后在浏览器打开 **`http://<你的NAS内网IP>:8780`**，设一个管理密码就能开始用！

> **补充几条常用小命令**：
> - 让「整文件夹只读共享」在 NAS 重启后也能自动恢复、关机不卡住（Docker 安装后建议运行一次）：
>   ```bash
>   sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh install-hooks
>   ```
> - 你的 NAS 没装 Docker？强制安装独立的绿色单文件版：
>   ```bash
>   curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh -s -- --mode binary
>   ```
> - 手动指定群晖或飞牛的硬盘路径与端口：
>   ```bash
>   curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh -s -- --mode docker --volume /volume1 --port 8780
>   ```

---

### 方式 3：威联通专属原生安装包（像手机装 App 一样点一下就装好）

> 注：`.qpkg` 是威联通（QNAP）专属的安装包格式；群晖、飞牛、绿联等品牌请用上面的「方式 1」或「方式 2」。

1. 打开 [**Releases 下载页**](https://github.com/HXHXXYXH/zerolink-nas/releases)，下载对应你机器芯片的安装包：
   - 绝大多数 Intel / AMD 威联通机型：下 `ZeroLinkNAS_<版本号>_x86_64.qpkg`
   - ARM 芯片机型：下 `ZeroLinkNAS_<版本号>_arm_64.qpkg`
2. 打开威联通桌面 **App Center → 右上角「手动安装」**，选中刚下载的 `.qpkg` 文件点安装。
3. 装完后威联通桌面上会直接出现 **ZeroLink-NAS** 图标，点开（端口 `8780`）就能用，**完全不需要安装 Container Station / Docker**！

---

## 小白一分钟名词小词典（看不懂技术词？点开看这里）

<details>
<summary>点开查看常见技术词汇的大白话翻译（完全不看也能正常使用本工具）</summary>

| 别人常说的专业词 | 大白话到底是什么意思？ |
|---|---|
| **Hard Link（硬链接）** | **单文件零空间分享**。把同一份硬盘文件在另一个文件夹也挂一个入口。不额外占硬盘，删掉分享入口时原文件毫发无损。唯一要求：原文件和目标文件夹必须在**同一块硬盘分区**里。 |
| **Read-Only Bind Mount（只读挂载）** | **整文件夹实时只读共享**。把主库里的整个文件夹实时“投影”到另一个共享文件夹里，而且由系统底层强制锁死为**只能看、不能删、不能改**。主库新下载了电影，投影那边 1 秒同步出现。 |
| **Inode（索引节点）** | **文件的身份证号**。只要两个文件入口的“身份证号”和硬盘分区号完全一样，就说明它们背后共用同一份真实数据，没有多占哪怕 1 字节空间。 |
| **nlink（链接计数）** | **这份文件目前总共有几份入口/分身**。`1` 表示只有原件自己；`2` 表示除了原件外，还零空间分享给了 1 个地方。本工具在取消分享前会强校验它 `>= 2`，保证绝不误删最后一份原件。 |
| **st_dev（设备号）** | **硬盘分区的门牌号**。用来核对原文件和目标目录是不是在同一块硬盘上。 |
| **Dry-Run（干跑 / 预演）** | **先演习一遍、绝不动真实硬盘**。点“先预演看看效果”会提前告诉你哪些文件准备放去哪、有没有重名冲突，确认无误再真正执行。 |
| **Docker / Container** | 可以理解成**给软件准备的独立打包盒**，群晖、威联通、飞牛、绿联只要装了 Docker，就能直接跑同一个软件，不用操心系统环境差异。 |
| **SMB ABE（访问枚举）** | **局域网共享“隐身术”**。开启之后，电视账号或家人账号用手机/电脑连 NAS 时，只能看到自己有权限的共享文件夹，连你的私人共享名字都完全看不见。 |
| **硬盘休眠友好** | 很多工具会在后台隔几分钟就扫描一遍整个硬盘，导致机械硬盘整天嗡嗡转睡不着觉。ZeroLink-NAS 后台**从不主动扫盘**，只有你点开网页手动浏览时才会按需读取。 |

</details>

<details>
<summary>点开查看：主流 NAS 硬盘路径对照表 & 国内离线导入 Docker 镜像方法</summary>

#### 主流 NAS 常见硬盘主路径

| NAS 品牌 / 系统 | 常见主硬盘路径 | 推荐安装方式 |
|---|---|---|
| **威联通（QNAP QTS / QuTS hero）** | `/share/CACHEDEV1_DATA` | 原生 `.qpkg` 或 一键脚本（Docker） |
| **群晖（Synology DSM）** | `/volume1` | 一键脚本（Docker） |
| **飞牛（fnOS）** | `/vol1` | 一键脚本（Docker） |
| **绿联（UGOS Pro）** | `/volume1` | 一键脚本（Docker） |
| **TrueNAS Scale / Unraid / 通用 Linux** | `/mnt/<存储池名>` 或 `/mnt/user` | Docker 或 独立绿色二进制版 |

#### 如果 NAS 无法直连外网拉取 Docker 镜像（离线导入法）

```bash
# 1. 在能正常上网的电脑上拉取并保存成单个文件
docker pull ghcr.io/hxhxxyxh/zerolink-nas:latest
docker save ghcr.io/hxhxxyxh/zerolink-nas:latest -o zerolink-nas.tar

# 2. 把 zerolink-nas.tar 传到 NAS 上，运行这一行导入即可
docker load -i zerolink-nas.tar
```

> 进阶说明：默认 [`docker-compose.yml`](./docker-compose.yml) 采用**免最高权限（无 `privileged`）的高安全协作模式**；如果你熟悉 Linux 容器并想尝试容器内直接穿透挂载，可参考 [`docker-compose.rshared.yml`](./docker-compose.rshared.yml)。

</details>

---

## 为什么可以放心装在存满重要数据的 NAS 上？

1. **绝不会偷偷删丢原件**：核心主库路径可以加入“原件保护区”彻底禁止删除；取消分享时强制要求至少留存 1 份原件（`分身数 >= 2`）；支持先“预演看效果”再执行。
2. **绝不越界乱碰系统文件**：后台严格锁定在你设置的硬盘范围之内，系统自动拦截各种路径跳转，连隐私关键词目录（如 `个人照片`、`敏感凭证`、`Private`）也会强拦截或弹窗二次确认。
3. **绝不打扰硬盘休眠、不触发威联通安全红字**：后台绝不定时扫描数据盘；在威联通上绝不改动敏感的 `autorun.sh`，不会触发安全中心告警，且自带关机防卡死保护。
4. **完全本地离线，隐私 0 上传**：整个网页面板打包在单个程序里，断网局域网也能毫秒级秒开，不连任何外部统计或 CDN。

---

## 遇到问题 / 提建议 / 开发者构建

- **任何问题都欢迎直接提 [GitHub Issue](https://github.com/HXHXXYXH/zerolink-nas/issues/new/choose)**（不用担心不懂技术，截图+大白话描述你的 NAS 品牌和遇到的问题就行！）；
- 开发者从源码编译与运行便携体验模式：
  ```bash
  go vet ./...
  go test -v -count=1 ./...
  CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/zerolink ./cmd/zerolink
  ./bin/zerolink demo --port 8780
  ```
- 贡献指南请看 [CONTRIBUTING.md](./CONTRIBUTING.md)，安全漏洞披露请看 [SECURITY.md](./SECURITY.md)。

## License

[MIT License](./LICENSE)
