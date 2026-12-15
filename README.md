# kcptun-panel

kcptun-panel 是一个用 Go 编写的轻量级 kcptun 客户端管理工具，提供内嵌的 Web 管理界面，用于集中管理多个版本的 kcptun 二进制文件和多个节点配置，并负责节点的启动、停止与自动重启。

## 功能特性

- **版本管理**：登记本机 kcptun 客户端二进制路径，可为版本设置名称和备注，自动执行 `-v` 检测并记录版本号，支持测试、编辑。
- **节点管理**：配置节点名称、备注、使用的 kcptun 版本、本地监听端口、远程服务端地址与端口、密钥、传输模式（fast3 / fast2 / fast / normal / manual）以及是否随服务自动启动。
- **进程守护**：启动节点后自动监控进程，异常退出时按指数退避（1s、2s、4s… 最长 16s）自动重启，并记录最近错误输出与重启次数。
- **概览面板**：展示版本数量、节点总数、自动启动数、运行中 / 已停止 / 重启中 / 异常数量，以及各节点状态。
- **服务端参数生成**：根据节点配置生成 kcptun 服务端启动参数，可一键复制。
- **随机密钥**：界面内可一键生成 16 位随机密钥。
- **持久化**：配置以 JSON 文件保存在可执行文件同目录，进程 PID 状态也会持久化，服务重启时会清理残留的 kcptun 子进程（Linux）。
- **单文件部署**：Web 静态资源通过 `go:embed` 内嵌，无外部运行时依赖。

## 目录结构

```text
.
├── main.go                  # 入口：HTTP 服务、配置加载、信号处理
├── service/
│   ├── api/                 # REST API 处理（概览、版本、节点）
│   ├── node/                # 节点进程管理与跨平台进程控制
│   └── store/               # JSON 配置存储
├── web/                     # 内嵌的 Web 管理界面
├── build_linux_amd64.bat    # Windows 下交叉编译 Linux amd64
├── build_linux_arm64.bat    # Windows 下交叉编译 Linux arm64
├── build_windows_amd64.bat  # 编译 Windows amd64
└── kcptun-panel.service   # systemd 服务示例
```

## 构建

需要 Go 1.23.6 或更高版本。

直接在当前平台构建：

```bash
go build -trimpath -ldflags="-s -w" -o kcptun-panel .
```

在 Windows 下交叉编译：

```bat
build_linux_amd64.bat
build_linux_arm64.bat
build_windows_amd64.bat
```

也可以手动指定目标平台：

```bash
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o kcptun-panel .
```

## 运行

```bash
./kcptun-panel --addr :8080
```

启动参数：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--addr` | `:8080` | HTTP 监听地址，例如 `127.0.0.1:8080` 或 `:8080` |
| `--version` | | 打印版本号并退出 |

启动后访问 `http://<主机>:8080` 即可进入管理界面。

## 使用说明

1. **添加版本**：在「版本管理」中填写 kcptun 客户端可执行文件的绝对路径（如 `/usr/local/bin/kcptun/client_linux_amd64`），点击「测试」确认可执行并读取版本；版本名称必填，备注选填，测试通过后如果版本名称留空会自动填入检测到的版本号。保存时同一路径不能重复添加。
2. **添加节点**：在「节点管理」中填写节点名称、选择版本、本地端口、模式、远程地址/端口和密钥，勾选「自动启动」后，节点创建时会立即启动，并在 kcptun-panel 重启时自动拉起。
3. **启停控制**：在节点列表中可随时启动或停止节点；编辑正在运行的节点会自动重启以应用新配置。
4. **服务端参数**：在节点操作中打开「服务端参数」弹窗，填写转发目标（默认 `127.0.0.1:<本地端口>`），生成并复制服务端启动参数，例如：

   ```text
   -l 0.0.0.0:20001 -t 127.0.0.1:8388 -key <密钥> -mode fast2
   ```

节点实际启动 kcptun 客户端时使用的参数为：

```text
-l :<本地端口> -r <远程地址>:<远程端口> -key <密钥> -mode <模式>
```

## 数据文件

以下文件位于 kcptun-panel 可执行文件所在目录：

- `config.json`：版本与节点配置。
- `kcptun-panel.pids.json`：当前托管的 kcptun 子进程 PID 列表，仅在存在运行中子进程时生成，用于服务重启后清理残留进程（Linux 下有效）。

## systemd 部署

仓库提供了示例服务文件 `kcptun-panel.service`。按实际路径和监听地址调整后，复制到 `/etc/systemd/system/`：

```ini
[Unit]
Description = kcptun-panel
After = network-online.target syslog.target
Wants = network-online.target

[Service]
Type=simple
ExecStart=/home/myuser/kcptun-panel/kcptun-panel --addr :8080
KillSignal=SIGTERM
TimeoutStopSec=5
KillMode=control-group
PrivateTmp=true
StandardOutput=syslog
StandardError=inherit

[Install]
WantedBy=multi-user.target
```

然后执行：

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now kcptun-panel
```

服务收到 `SIGTERM` 或 `SIGINT` 时会先停止 HTTP 服务，再终止所有托管的 kcptun 子进程。

### 无 systemd 环境

在 OpenRC、SysVinit、容器或普通终端等无 systemd 的环境中，可直接以后台方式运行。例如使用 `nohup`：

```bash
cd /home/myuser/kcptun-panel
nohup ./kcptun-panel --addr :8080 > kcptun-panel.log 2>&1 &
```

也可以使用 `screen`、`tmux` 或 `supervisord` 等工具保持进程常驻。需要注意：

- 应使用绝对值路径并确保 `sudo` 或不同工作目录下也能访问 kcptun 二进制，配置文件和 PID 文件始终位于 kcptun-panel 可执行文件所在目录。
- 若需要开机自启，可使用发行版自带的服务管理（如 OpenRC 的 `rc-service`、SysVinit 脚本）或 `@reboot` cron 等方式启动上述命令。
- 无 systemd 时停止服务需向进程发送 `SIGTERM`（如 `kill <pid>`），以便其优雅停止托管的 kcptun 子进程；在 Linux 下即使进程被强制终止，子进程也会随父进程退出。

## API 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/overview` | 获取概览统计信息 |
| GET | `/api/versions` | 列出已添加的版本 |
| POST | `/api/versions` | 添加版本（请求体：`{"path": "...", "name": "...", "remark": "..."}`） |
| PUT | `/api/versions/{id}` | 更新版本 |
| POST | `/api/versions/test` | 测试二进制路径并返回版本 |
| GET | `/api/nodes` | 列出节点及其运行状态 |
| POST | `/api/nodes` | 添加节点 |
| PUT | `/api/nodes/{id}` | 更新节点 |
| DELETE | `/api/nodes/{id}` | 删除节点并停止其进程 |
| POST | `/api/nodes/{id}/start` | 启动节点 |
| POST | `/api/nodes/{id}/stop` | 停止节点 |

节点请求体字段：`name`、`remark`、`version_id`、`local_port`、`remote_host`、`remote_port`、`key`、`mode`、`enable`。

## 平台说明

- Linux 下使用独立进程组管理子进程，停止时先发送 `SIGTERM`，超时后发送 `SIGKILL`；kcptun-panel 异常退出时，子进程也会因 `Pdeathsig` 被终止。
- 其他平台（包括 Windows）通过直接 `Kill` 终止子进程，且不会在启动时清理残留的 kcptun 进程。
