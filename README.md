# SmartPingNext

[English](./README_EN.md) · [快速开始](#快速开始) · [监控与节点顺序](#监控与节点顺序) · [从源码构建](#从源码构建) · [技术参考](./docs/reference.md)

[![GitHub Release](https://img.shields.io/github/v/release/Antman2023/SmartPingNext)](https://github.com/Antman2023/SmartPingNext/releases/latest)
[![CI](https://github.com/Antman2023/SmartPingNext/actions/workflows/build.yml/badge.svg?branch=master)](https://github.com/Antman2023/SmartPingNext/actions/workflows/build.yml)
[![Docker Hub](https://img.shields.io/docker/pulls/pathletboy/smartping-next)](https://hub.docker.com/r/pathletboy/smartping-next)
[![Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](./LICENSE)

SmartPingNext 持续记录 IPv4 和 IPv6 节点之间的延迟与丢包率。可以从一个节点查看出站曲线，也可以切换到反向监控，比较其他探测节点到本机的链路。每个节点使用本地 SQLite 存储数据，前端和默认配置都打包在单个可执行文件中。

![正向监控紧凑模式，展示 12 个目标的延迟与丢包曲线（模拟数据）](./assets/界面展示.png)

在系统配置中设置拓扑监控的延迟和丢包阈值，触发时可执行 MTR。延迟地图按省份和运营商展示结果。检测工具支持多节点并行检测，可按平均延迟或丢包率排序。

界面支持中英文和深浅主题切换。在「系统配置」中可以导入和导出配置，导入后需保存才会生效。

## 快速开始

选择 Docker 或对应平台的发布包。启动后在服务所在主机打开 **[http://127.0.0.1:8899/](http://127.0.0.1:8899/)**。

> 默认配置密码为 `smartping`，用于保存设置等操作。请限制管理页面的访问范围。修改密码时，先停止服务，编辑 `conf/config.json` 的 `Password` 字段，再启动服务。首次保存前若只有 `conf/config-base.json`，先将其复制为 `conf/config.json`。

### Docker

镜像支持 `linux/amd64`、`linux/arm64` 和 `linux/arm/v7`。以下示例仅在本机发布端口，使用命名卷保存配置、历史数据和日志。

```bash
docker run -d \
  --name smartping \
  -p 127.0.0.1:8899:8899 \
  -v smartping-conf:/app/conf \
  -v smartping-db:/app/db \
  -v smartping-logs:/app/logs \
  --restart unless-stopped \
  pathletboy/smartping-next:latest
```

要固定版本，可将 `latest` 换成 [`v1.9.2`](https://github.com/Antman2023/SmartPingNext/releases/tag/v1.9.2)。也可以在仓库根目录运行 `docker compose up -d`。仓库的 [Compose 文件](./docker-compose.yml) 默认在所有主机接口发布 8899 端口。

如需自行构建镜像，在仓库根目录执行 `docker build -t smartping-next:local .`，将运行命令末尾的镜像名替换为 `smartping-next:local`。

需要探测 IPv6 目标时，请先查看 [Docker 双栈网络](#docker-双栈网络)。

### 下载发布版

| 平台 | 架构 | 文件 |
|------|------|------|
| Linux | amd64 | [smartping-linux-amd64.tar.gz](https://github.com/Antman2023/SmartPingNext/releases/latest/download/smartping-linux-amd64.tar.gz) |
| Linux | arm64 | [smartping-linux-arm64.tar.gz](https://github.com/Antman2023/SmartPingNext/releases/latest/download/smartping-linux-arm64.tar.gz) |
| Linux | armv7 | [smartping-linux-armv7.tar.gz](https://github.com/Antman2023/SmartPingNext/releases/latest/download/smartping-linux-armv7.tar.gz) |
| Windows | amd64 | [smartping-windows-amd64.zip](https://github.com/Antman2023/SmartPingNext/releases/latest/download/smartping-windows-amd64.zip) |
| macOS | arm64 | [smartping-darwin-arm64.tar.gz](https://github.com/Antman2023/SmartPingNext/releases/latest/download/smartping-darwin-arm64.tar.gz) |

Linux 和 macOS 在可写目录中解压并运行。以下以 Linux amd64 为例，其他平台请替换文件名。

```bash
tar -xzf smartping-linux-amd64.tar.gz
./smartping
```

Windows 解压后运行 `smartping.exe`。程序在可执行文件旁创建 `conf/`、`db/` 和 `logs/`。如果无法发送 Ping，请检查进程的原始套接字权限，以及网络是否允许 ICMP 回显。

## 添加第一个监控目标

1. 在「系统配置」中点击「添加节点」，输入名称和 IP 地址。普通 Ping 目标无需勾选「探测节点」。
2. 在 **本机所在行** 点击「Ping配置」，选中新目标并确认。
3. 输入配置密码并保存，返回「正向监控」。等到首轮采样完成后，点击目标卡片查看历史曲线。

「探测节点」用于标记已运行 SmartPing 服务、可以发起探测的节点。勾选这个选项不会自动安装服务。

## 监控与节点顺序

在「系统配置」中编辑本机节点的名称并保存，浏览器标签页就会显示「正向监控 - 阿里云-香港」这样的标题。默认名称「本机」仍显示为 SmartPingNext。切换远程探测节点时，标签页保留当前服务器的名称。

点击右上角齿轮，在「界面设置 → 监控布局」选择普通模式或紧凑模式。正向和反向监控共用布局和每页数量，浏览器会记住选择。可按名称或 IP 搜索目标，点击左上角的 **SmartPingNext** 返回正向监控。

| 使用场景 | 建议设置 |
| --- | --- |
| 日常查看 | 默认「自动」，也可固定每页显示 10、12、16、20、24、30、36、40、48、50 或 96 个 |
| 自动适配窗口 | 选择「自动」，根据可用高度和网格列数显示整行目标。窗口、侧栏或紧凑模式变化时会重新计算 |
| 半屏对比 | 先试每页 16 个。开启「紧凑模式」并选 24 个，可在约 1708 × 1311 的视口中显示 4 列 6 行，实际布局取决于缩放比例和可用空间 |
| 连续浏览 | 选择「全部」显示所有匹配项。当前页超过 48 个目标时，仅在视口附近渲染图表 |

卡片圆点表示数据加载状态。蓝色表示加载中，绿色表示已加载，橙色表示刷新失败但保留上次曲线，红色表示加载失败。判断链路质量请查看延迟和丢包曲线。

「加载失败」仅在图表数据未能加载或刷新时显示。即使丢包率为 100%，只要数据读取成功，仍计入「已加载」。

切换探测节点时，右侧列表保留当前访问的服务器上配置的节点和地址。远端返回的本机地址可能也是 `127.0.0.1`，高亮仍指向你选中的节点。跨主机互相探测时，请使用对端可达的地址，回环地址只指向发起探测的主机。

在「系统配置」中拖动序号旁的手柄，或点开序号菜单移动、置顶、置底。也可按名称或 IP 排序。输入配置密码保存后，节点按可选的 `Network[地址].Order` 正整数升序显示，未排序的节点排在后面。恢复默认会移除排序字段。展示顺序不改写 `Ping` 数组或拓扑规则。正向监控、反向监控和 Ping 目标选择列表按节点分组，同一节点的 IPv4 排在 IPv6 前，即使主地址是 IPv6。已有配置无需清空或重新勾选目标。

### 排查 IPv4 图表丢包

定时 Ping 在一轮中出现失败时，查看探针的 `logs/info.log`，搜索 `[ping-round]` 和图表对应的分钟。图表仍按失败探测占比统计，单凭曲线无法区分网络丢包和本机错误。

- `timeouts` 表示截止前未收到匹配回复。`unreachable` 和 `not_reached` 分别表示目标不可达和未到达终点。
- `local_errors` 包括套接字和发送错误。先检查 `first_local_error`。域名解析失败单独记录为 `resolve_error`。
- 如需核对抓包，可短时设置 `SMARTPING_LOG_LEVEL=debug` 并重启探针，在 `logs/debug.log` 中搜索 `[ping-probe]`。按目标、时间和 ICMP 的 `id`、`seq` 比对同一侧的请求与回复。NAT 可能改写标识符。排查后恢复默认日志级别，分享日志前请隐藏敏感地址。

IPv4 探测在同一序列周期内复用 ICMP 标识符，序列号回绕时更换标识符，减少频繁更换标识符可能带来的连接跟踪开销。IPv6 保留原有行为。

## 双栈节点和自定义线路

### 同一台服务器使用两个 IP

在「系统配置」中添加或编辑节点。主地址可以是 IPv4 或 IPv6，在「另一协议地址」填写同一台机器的另一个可达地址。单栈节点留空即可。两个地址必须全局唯一。不要用回环地址代替缺失的公网地址。

例如，下面是 `Network` 中两个节点的配置。A 会分别探测 B 的两个地址，B 也会分别探测 A 的两个地址。

```json
{
  "192.0.2.1": {
    "Name": "A", "Addr": "192.0.2.1", "AlternateAddr": "2001:db8::1",
    "Smartping": true, "Ping": ["192.0.2.2", "2001:db8::2"], "Topology": []
  },
  "192.0.2.2": {
    "Name": "B", "Addr": "192.0.2.2", "AlternateAddr": "2001:db8::2",
    "Smartping": true, "Ping": ["192.0.2.1", "2001:db8::1"], "Topology": []
  }
}
```

- 在「Ping配置」里切换 IPv4 和 IPv6，分别勾选目标。切换时保留另一组选择。两组地址共用原有的 `Ping` 列表。目标决定使用 ICMPv4 或 ICMPv6，具体源地址由系统路由选择。
- 正向监控按目标地址筛选。反向监控按所选节点对应协议的地址匹配其他节点的 `Ping` 列表。选择具体协议时，远端探测节点还需要有该协议可达的 Web 服务。本机入口仍可用于切回本地。
- 托管模式会用本机配置的 IP 匹配远端节点的 `Addr` 或 `AlternateAddr`，匹配后按远端主地址识别节点。不会自动扫描网卡。拓扑规则仍引用主地址。
- **迁移前请备份配置并先升级所有探测端**。原有单地址配置可直接使用。旧版拆分的两条记录不会自动合并。建议在导出的配置中合并两条记录的 `Ping` 列表并去重，把另一地址写入 `AlternateAddr`，移除重复记录，检查拓扑引用后再导入或下发。历史数据按目标地址原文查询，请保留 IPv6 的原有拼写。

### 延迟地图

在「系统配置」中打开省份，输入线路名（如 `CN2` 或 `教育网`），点击「新增线路」，每行填一个 IPv4 或 IPv6 地址。不同省份使用相同名称即可在同一地图中查看。配置中自定义线路使用 `line:CN2` 这样的键，内置三网的键不变。

实时地图显示当前节点最近 5 分钟内最新的有效采样，并标注实际采样时间。超过 5 分钟没有可用数据时，页面会提示。手动选择历史时间只查询指定分钟。

地图默认显示「全部线路」，每个省份按该省各线路中最低的平均延迟着色。悬停可查看各运营商和自定义线路的省级平均延迟，也可以选定一个省份持续对比，或切换到单条线路。右侧节点列表包含本机，切换到远端后可以返回本机。浏览器会记住协议、线路和对比省份。

协议选择「全部」时显示综合结果。新采样同时保存两种协议各自的结果，旧数据仅在「全部」中可见，避免将历史综合值误标为某一种协议。

### 检测工具

Ping 和 MTR 均可选择目标协议。「自动」优先解析 IPv4，没有 IPv4 时使用 IPv6。指定 IPv4 或 IPv6 后仅使用对应地址，解析失败时不会切换协议。选择的是目标地址协议，探针管理地址无需改变。请同步升级远端探针，旧版可能忽略协议选择。

订阅模式下也可勾选「本机」，由当前服务直接执行检测，无需代理回环地址。

### 手动 MTR

在「检测工具」中选择 MTR，填写目标地址，勾选已升级的探针后点击「检测」。每个探针完成后显示逐跳地址、发包数、丢包率和延迟。可随时停止。中间路由器可能不回复 ICMP，单跳丢包不一定表示终点丢包。

手动检测沿用 Ping 的访问控制和频率限制，每台探针最多同时运行 2 个手动 MTR 任务。每次最多 32 跳，连续 6 跳无响应时停止发现新跳，探测超时为 50 秒。

## IPv6 配置

- 节点地址填写 `2001:db8::1` 这样的裸地址。配置文件中的 `Network` 键、`Addr` 和对应的 Ping、拓扑引用要使用相同写法。地图探测也接受 IPv6 地址。不要填写端口、方括号、接口区域标识或 IPv4 映射地址。
- 浏览器访问节点时使用方括号，例如 `http://[2001:db8::1]:8899/`。界面会自动为远程节点请求添加方括号。
- 示例地址仅用于文档。部署时请确认主机或容器能通过 IPv6 到达目标，进程有原始套接字权限，网络允许 ICMPv6 回显和差错报文。

### Docker 双栈网络

默认桥接网络通常只给容器分配 IPv4 地址。发布 Web 端口不会为容器增加 IPv6 出站路由。先确认宿主机能通过 IPv6 到达目标，再选一种部署方式。

**使用双栈网桥**（Docker Engine 27+）。仓库中的 [IPv6 覆盖文件](./docker-compose.ipv6.yml) 在项目默认网络上启用 IPv6，保留原有 IPv4、端口和数据卷。新部署在仓库根目录执行

```bash
docker compose -f docker-compose.yml -f docker-compose.ipv6.yml config
docker compose -f docker-compose.yml -f docker-compose.ipv6.yml up -d
docker exec smartping ip -6 addr
docker exec smartping ip -6 route
```

已有 IPv4 网络需要重建时，先备份并安排停机，在原 Compose 项目下执行 `docker compose down`，保留命名卷，再执行上面的命令。不要添加 `-v`。后续更新也要同时指定两个文件。

若使用 `docker run`，先执行 `docker network create --ipv6 smartping-dual`，再在快速开始的运行命令中加入 `--network smartping-dual`，保留原端口映射。

**Linux 主机网络**。也可将快速开始命令中的 `-p 127.0.0.1:8899:8899` 替换为 `--network host`，容器直接使用宿主机网络。此时端口映射不生效，请确认 8899 未被占用，并限制管理端口的访问来源。

**排查**。检查容器是否有非回环 IPv6 地址和默认路由。创建网桥时若提示 `ip6tables` 的 `filter` 表不可用，请检查宿主机内核及 Docker 防火墙后端的 IPv6 支持。若已有路由但探测失败，请检查 IPv6 转发、出站路由或地址转换、ICMPv6 规则和容器的 `NET_RAW` 权限。

## 云端配置

在「系统配置 → 云端」选择接入方式，填写配置文件的 HTTPS 地址，输入一次本机配置密码并保存。首次接入会先下载、校验并同步。失败时保留原配置。「测试连接」只做检查，可跳过。

| 接入方式 | 适用设备 | 默认行为 |
|---|---|---|
| 托管模式 | 已在主控登记的互测节点 | 本机 IP 必须匹配主地址或备用地址。未匹配会报错，不会自动切换模式。「高级选项」默认折叠，三项保留设置默认关闭。 |
| 订阅模式 | 未登记的公网设备、内网路由器等单向探测端 | 无需预建模板。默认开启三项保留设置。已登记的非回环地址应选择托管模式。 |

例如，家庭路由器使用 `127.0.0.1`，只需选择订阅模式，模板留空。首次同步默认勾选主控和其他探针的非回环地址，即使主控没有探测自己。普通外网目标也会出现在候选列表，可在本机行的「Ping配置」里勾选。订阅不会把路由器注册为远程探针。

两种模式都要求接收端有权访问配置地址。订阅模式保留本机访问白名单，托管模式沿用云端授权。同步保留本机名称、端口、版本和密码。旧版未设置角色的配置沿用原有匹配和模板规则。

保存后每分钟同步，也可点击「立即同步」或「刷新状态」。切回本地并保存即可停止同步。普通配置响应不返回云端地址。已保存地址时，`Mode.EndpointConfigured` 为字符串 `"true"`，留空保存会沿用原地址。网页导出不包含云端地址。

### 从订阅模式切换到托管模式

1. 在主控上登记这台设备的地址并勾选「探测节点」。双栈地址填在同一行。等待订阅端同步该行，或在订阅模式下点击「立即同步」。
2. 在订阅端选择「托管模式」，从「本机节点」中选中这台设备。请核对节点名及主备地址，避免误选其他机器。
3. 输入一次本机配置密码并保存。系统重新获取主控配置，校验所选探针并使用最新主备地址，无需先切回本地或删除重复行。校验失败时仍使用原订阅配置。

两种模式的「高级选项」默认折叠。切换到托管模式时，三项保留设置默认关闭。如需沿用本机设置，请在保存前展开并勾选。保留 Ping 目标时会去掉新本机的主备地址。

### 为内网设备下发探测模板

多台订阅设备需要统一目标时，在主控的「系统配置 → 探测模板」新建模板并勾选 IPv4 或 IPv6 目标。订阅端可直接填写模板名，或通过「测试连接」获取备选列表。输入模板名时默认关闭「保留本机 → Ping 目标」，以跟随模板更新。删除或改名之前，请先切换订阅端使用的模板。

### 在云端模式保留本机设置

在「高级选项 → 保留本机」勾选需要的项目，编辑节点表后输入密码保存。取消勾选后，下次成功同步时恢复对应的云端设置。

- **节点排序**。用拖动、下拉菜单或排序按钮调整顺序。首次订阅时若本机尚未排序，会沿用主控排序。后续同步保留本机调整，新增节点排在已有排序的节点之后。
- **Ping 目标**。在本机行点击「Ping配置」选择目标。清空列表会停止本机探测。云端删除的地址会自动移除，新增地址需要手动勾选。
- **拓扑配置**。在本机行点击「拓扑配置」选择目标并设置告警阈值。目标改名后名称会更新，主地址不再存在的规则会移除。其他节点仍使用云端规则。

本机行的「编辑」可随时修改本机名称。云端模式下主地址和备用地址只读，以免影响节点匹配。

反向监控跳过回环地址（127.0.0.0/8 和 ::1），保留可用的双栈、内网和 VPN 地址。本机仅有回环地址时，页面优先尝试当前标签页上次有数据的探针，再按列表顺序查找。首张有效图表返回后即可查看，其余图表继续加载。可随时手动选择其他探针。本机主动探测的结果仍在正向监控中查看。

## 从源码构建

需要 Go 1.24+，以及 Node.js 20.x（20.19 起）、22.x（22.13 起）或 24 及以上版本。

```bash
# 前端
cd web
npm ci
npm run build:embed

# 后端
cd ..
go build -o smartping ./src
```

`build:embed` 支持 Windows、Linux 和 macOS，会在前端构建成功后替换 `src/static/html` 中的生成文件，避免重复复制产生嵌套目录或打包旧资源。仅开发前端时仍可使用 `npm run build`。

### 本地开发与验证

完成上述前端构建后，启动上一步构建的程序（Linux/macOS 使用 `./smartping`；Windows 可先执行 `go build -o smartping.exe ./src`，再运行 `.\smartping.exe`），再打开另一个终端进入 `web` 并运行 `npm run dev`。浏览器访问终端显示的开发地址（默认端口 3000），API 请求会代理到 `http://localhost:8899`。

运行时配置、数据库和日志存放在可执行文件旁的目录中。为保留开发数据，使用固定位置的构建产物，而非 `go run` 的临时程序。

可在 `web/.env.development.local` 中覆盖以下设置，修改后重启开发服务：

| 变量 | 默认值 | 用途 |
|------|--------|------|
| `VITE_PROXY_TARGET` | `http://localhost:8899` | 开发代理的后端地址 |
| `VITE_API_BASE_URL` | `/api` | 浏览器请求的 API 前缀，包含配置和密码验证接口 |
| `VITE_API_TIMEOUT` | `15000` | 普通 API 请求超时，单位为毫秒；节点代理请求会留出额外响应时间 |
| `VITE_DEFAULT_TIME_RANGE` | `6` | 正向与反向详情的默认小时数，允许 1 分钟至 31 天；无效值回退到 6 小时 |

使用开发代理时保留 `/api` 前缀，只修改 `VITE_PROXY_TARGET`。代理保留浏览器的 `Host` 和 `Origin`，以兼容后端对配置操作的来源检查。`VITE_` 变量会进入前端代码，不能用于保存密码；生产环境修改这些变量后需要重新构建前端及 Go 程序。

```bash
# web 目录：测试与静态检查（包括本地代理集成测试）
npm test
npm run lint

# 项目根目录：后端测试与静态检查
go test ./src/...
go vet ./src/...
```

Windows 上可使用 Zig 运行 Go 数据竞争检测：安装 Go 和 Zig 并加入 PATH 后，在项目根目录执行 `pwsh -File scripts/test-race-windows.ps1`。脚本使用 `zig cc`，为 race 测试补充 Windows 同步库和固定加载方式，并在退出时恢复环境变量；正式构建仍不依赖 CGO。此流程已在 Go 1.27.1、Zig 0.16.0、Windows amd64 上验证。

资源同步会先完整复制到临时目录，再替换旧版。复制失败会保留旧版，替换失败会尝试恢复旧版；如果恢复也失败，命令会报告保留的备份路径，便于手动恢复。

部署到子路径（例如 `/smartping/`）时，先在 `web/.env.local` 设置 `VITE_API_BASE_URL=/smartping/api`，然后在 `web/` 下运行：

```bash
npm run build -- --base=/smartping/
node scripts/sync-embed.mjs
```

随后重新构建后端。反向代理需要将 `/smartping/` 下的请求转发给 SmartPing，并去掉该前缀（例如 `/smartping/api/config.json` 转发为 `/api/config.json`）。前端路由与静态资源会使用构建时指定的基路径。

## API 端点

| 端点 | 方法 | 描述 |
|------|------|------|
| `/api/config.json` | GET | 获取配置 |
| `/api/ping.json` | GET | 获取 PING 数据 |
| `/api/topology.json` | GET | 获取拓扑状态 |
| `/api/alert.json` | GET | 获取报警日志 |
| `/api/mapping.json` | GET | 获取地图数据 |
| `/api/tools.json` | GET | ICMP Ping |
| `/api/mtr.json` | GET | 手动 MTR，参数 `t` 为目标地址 |
| `/api/cloud.json` | POST | 配置密码验证后测试或同步（表单字段 `password`、`action=test/sync`，测试可指定 `endpoint`） |
| `/api/verify-password.json` | POST | 验证配置密码 |
| `/api/saveconfig.json` | POST | 保存配置 |
| `/api/proxy.json` | GET | 代理访问远程节点 |

更多内容见[技术参考](./docs/reference.md)，包括目录结构、日志轮转、配置校验、采样与 API 响应细节。

## 项目贡献

欢迎提交 PR 或 [Issue](https://github.com/Antman2023/SmartPingNext/issues/)。反馈问题时，请附上版本、部署方式和复现步骤。遇到布局问题时，浏览器窗口尺寸、缩放比例和脱敏截图也很有帮助。

## 致谢

本项目基于 [smartping/smartping](https://github.com/smartping/smartping) 开发。感谢原作者和所有提交代码、反馈问题及提供复现截图的用户。

特别感谢以下用户通过 Issue 提出建议，帮助我们改进 SmartPingNext。

- [@mouyuemoyu](https://github.com/mouyuemoyu) 建议按平均延迟或丢包率对检测结果排序，并支持批量选择 Ping 目标（[#3](https://github.com/Antman2023/SmartPingNext/issues/3)）。
- [@lloyd18](https://github.com/lloyd18) 建议增加 IPv6 支持和云端配置管理界面，并允许用户调整节点顺序和每页目标数。还多次提供截图，复测移动端布局并反馈深色模式下的显示问题（[#10](https://github.com/Antman2023/SmartPingNext/issues/10)、[#12](https://github.com/Antman2023/SmartPingNext/issues/12)、[#14](https://github.com/Antman2023/SmartPingNext/issues/14)）。
