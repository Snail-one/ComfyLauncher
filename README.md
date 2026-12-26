# ComfyLauncher

Windows 版 Go 托盘启动器。仅需将 ComfyLauncher.exe 放在 ComfyUI 的 main.py 旁边。首次运行在 EXE 旁创建 ComfyLauncher 文件夹，存放配置。工作目录始终为 EXE 所在目录，旧配置中的 Directory 字段会被忽略。双击后执行 uv run --no-sync python -u main.py --port 28158 --enable-manager。服务就绪后打开浏览器。使用 ComfyUI 自己的默认目录，不管理任何模型路径。

## 使用

- 在任务栏隐藏图标区找到 ComfyUI 官方图标。左键启动或打开网页，右键打开管理菜单。
- 实时日志按信息（含成功）、警告和错误筛选。Ctrl+F 聚焦搜索框，Enter 或 F3 高亮下一处匹配，Esc 清空搜索。查找会暂停自动滚动。复制时优先复制选区，没有选区则复制当前筛选结果。清空会移除全部内存日志。关闭窗口只收起日志。仅在内存中保留最近 2000 条，退出启动器后释放。
- 外部运行表示检测到已有服务。启动器不会接管、停止它或抓取它的控制台日志，可在日志窗口点击“服务日志”打开 ComfyUI 的日志文件。
- 停止、重启以及“停止服务并退出”会终止本启动器创建的进程树。请先让生成任务完成。强行结束启动器也会关闭关联服务。
- 菜单顶部显示本机服务返回的版本、显存和系统内存。服务运行时打开菜单立即查询硬件信息，之后每秒刷新一次。收起后由进程退出事件跟踪本启动器启动的服务，外部服务每 10 秒仅检查一次端口。启动期间每秒检测就绪状态，停止后暂停查询。使用方向键和 Enter 操作菜单，Esc 返回，点击外部关闭。启动设置自动保存，Manager 在下次启动服务时生效。服务运行期间更新管理不可用。
- 单独更新 ComfyUI 会拉取源码并安装主依赖。同步 Manager 依赖按本地 manager_requirements.txt 安装指定版本。检查本地依赖执行 git status 和 uv pip install --dry-run。确认全部更新后执行 git pull --ff-only，再用 uv 安装 requirements.txt 与 manager_requirements.txt。更新期间请勿关闭进程，依赖安装失败时源码可能已更新。

## 配置和编译

通过托盘菜单在记事本编辑 launcher.json，退出再打开生效。Port 为本地端口，AutoStart 为打开启动器时启动服务，AutoBrowser 控制服务就绪后打开浏览器，Manager 控制 --enable-manager。Args 是额外参数数组，默认留空。

运行需要现有 ComfyUI 虚拟环境，uv 和 Git 在 PATH 中。双击 Build.bat 编译 Windows x64 版本。脚本运行 go vet 和测试，成功后在项目目录生成 ComfyLauncher.exe，不会自动部署。替换 internal/desktop/assets/comfy.ico 后运行 Build.bat --icons 重新生成图标资源。如需从官方 comfy-logo-single.svg 重建全部尺寸，请安装 ImageMagick 7 并执行 Build.bat --svg。普通编译无需 ImageMagick。命令行调用时可追加 --no-pause 跳过暂停。

## 项目结构

| 目录 | 职责 |
|---|---|
| `cmd/comfylauncher` | Windows 程序入口，调用 desktop.Run |
| `internal/desktop` | Win32 消息循环、托盘、日志窗口、DPI 与服务控制 |
| `internal/desktop/assets` | 官方 ICO 源文件，生成的 Windows 资源与 desktop 包一起编译 |
| `internal/config` | 相对于 EXE 的配置路径、默认值、参数校验 |
| `internal/comfy` | 服务识别、启动参数、预检和更新顺序 |
| `internal/process` | Windows Job Object、端口锁、输出管道 |
| `internal/logtext` | 控制序列清理、时间戳和日志等级解析 |

控制器通过回调连接 ComfyUI 命令与 Windows 进程。工作线程通过事件队列把状态和输出交给窗口线程。测试与对应包放在一起。

在仓库根目录运行 `go test ./...`。桌面集成测试需要先编译 EXE 并退出已有启动器，在 PowerShell 设置 `$env:COMFY_TRAY_TEST="1"` 后运行 `go test -count=1 -run TestTraySmoke ./internal/desktop`。测试使用临时目录，不启动真实服务。
启动时若端口不可用，可取消、重试或选择建议端口。启动器最多向后检查 100 个端口，仅在选择「使用新端口」后保存端口并重新启动服务。识别到已有 ComfyUI 时直接打开网页。
ComfyUI 就绪后，打开托盘菜单会通过 NVIDIA 驱动自带的 NVML 每秒读取温度、GPU 负载和功耗。关闭菜单即停止采集。温度低于 60°C 显示绿色，60–79°C 显示黄色，80°C 起显示红色。无法读取或存在多张同名显卡时显示 —。
风扇一栏显示 NVML 报告的实际转速（RPM），多个通道用斜线分隔。所有通道均为零时显示停转，无法读取的通道显示 —。
