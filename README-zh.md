[![](https://goreportcard.com/badge/linuxsuren/http-downloader)](https://goreportcard.com/report/linuxsuren/github-go)
[![](http://img.shields.io/badge/godoc-reference-5272B4.svg?style=flat-square)](https://godoc.org/github.com/linuxsuren/http-downloader)
[![Contributors](https://img.shields.io/github/contributors/linuxsuren/http-downloader.svg)](https://github.com/linuxsuren/github-go/graphs/contributors)
[![GitHub release](https://img.shields.io/github/release/linuxsuren/http-downloader.svg?label=release)](https://github.com/linuxsuren/github-go/releases/latest)
![GitHub All Releases](https://img.shields.io/github/downloads/linuxsuren/http-downloader/total)

<p align="center"><img src="docs/logo.svg" width="120" alt="http-downloader logo"></p>

# 入门

`hd` 是一个基于 HTTP 协议的下载工具。

通过命令：`brew install linuxsuren/linuxsuren/hd` 来安装

或者，对于 Linux 用户可以直接通过命令下载：
```shell
curl -L https://github.com/linuxsuren/http-downloader/releases/latest/download/hd-linux-amd64.tar.gz | tar xzv
mv hd /usr/local/bin
```

想要浏览该项目的代码吗？[GitPod](https://gitpod.io/#https://github.com/linuxsuren/http-downloader) 绝对可以帮助你！

# 用法

```shell
hd get https://github.com/jenkins-zh/jenkins-cli/releases/latest/download/jcli-linux-amd64.tar.gz --thread 6
```

或者，用一个更加简便的办法：

```shell
hd get jenkins-zh/jenkins-cli/jcli -t 6
```

获取，你也可以安装一个来自 GitHub 的软件包：

```shell
hd install jenkins-zh/jenkins-cli/jcli -t 6
```

或者，你也可以从 GitHub 上下载预发布的二进制包：

```shell
hd get --pre ks
```

## 下载 GitHub 私有仓库的 Release 附件

设置 `GH_TOKEN` 或 `GITHUB_TOKEN`，前者优先。令牌需要对目标仓库具有
**Contents 只读权限**。如果已登录 GitHub CLI，可以这样下载指定版本或最新版：

```shell
GH_TOKEN="$(gh auth token)" hd get https://github.com/OWNER/REPO/releases/download/v1.0.0/tool.zip
GH_TOKEN="$(gh auth token)" hd get https://github.com/OWNER/REPO/releases/latest/download/tool.zip
```

版本查询、`hd install` 和 `hd upgrade` 也会使用该令牌。设置令牌后，GitHub Release
附件通过 GitHub API 下载，不经过下载加速镜像。

未设置令牌时，CLI 先按原配置匿名访问，包括使用已配置的加速镜像。仅当 GitHub Release
附件或版本查询返回 404 时，hd 才尝试运行 `gh auth token --hostname github.com`。
如果本机已登录，hd 会绕过加速镜像，通过 GitHub API 重试一次；否则保留原始 404。
若不希望首次请求也经过镜像，请按上面的示例显式设置令牌。
`hd web` 不会自动读取本机 gh 凭据。只有在信任所有能访问控制台的用户时，才应带令牌运行它。

# 功能

* 基于 HTTP 协议下载文件的 Golang 工具库
* 多线程
* 断点续传 (TODO)
* 对 GitHub release 文件下载（安装）友好

## 管理已安装的工具
通过 `hd install` 安装的每一个工具都会被记录到 `~/.config/hd-installed.yaml` 中，你可以用以下的命令来管理它们：

查看已安装的工具（支持表格和 JSON 输出）：

```shell
hd list
hd list -o json
```

删除已安装的工具（删除二进制文件和记录）：

```shell
hd remove jcli
hd remove jcli --keep-record
```

升级已安装的工具到最新版本：

```shell
hd upgrade
hd upgrade jcli
```

把已安装的工具跑成 systemd 服务，默认装在用户级
（`~/.config/systemd/user/hd-<工具名>.service`，无需 sudo）：

```shell
hd service add jcli --command "server --port 8080"
hd service list           # 列出 hd 添加的用户级服务，包含已停止的服务
hd service list --system  # 列出 hd 添加的系统级服务
hd service status jcli
hd service remove jcli
```

未通过 hd 安装的程序也可以注册。指定 `PATH` 中的命令名或可执行文件的绝对路径，
例如 `hd service add compose-installer` 或 `hd service add /usr/local/bin/compose-installer`。
两种写法使用同一个服务名，均可用 `hd service status compose-installer` 查看状态。
外部程序的 `--command` 只写入服务，不会创建或修改 hd 安装记录。
对按名称注册的 hd 已登记工具，`--command` 也会保存为网页控制台的启动命令。
加 `--system` 则装到 `/etc/systemd/system/` 并走 sudo。

## 网页控制台
把浏览器作为工具的统一使用入口：

```shell
hd web
```

打开 http://127.0.0.1:8080 即可：

* 在一个列表里看到全部工具，已安装与未安装混排展示，绿色徽标区分安装状态，列表支持按名称双向排序
* 搜索可安装的软件包，或者按分类浏览，支持表格与卡片两种展示方式
* 安装任意发布版本，升级与降级都支持
* 为下载选择 GitHub 加速代理，候选项来自 hd 的配置和 hd-home，也支持自定义地址
* 在新的终端窗口中打开已安装的工具
* 直接打开 web 工具的链接，软件包可以在 [hd-home](https://github.com/LinuxSuRen/hd-home) 中通过 `homepage` 字段声明入口链接

安装/升级的日志会实时输出到页面中。

可以用 `--port` 修改端口，用 `--listen` 修改监听地址。
如果端口已被占用，服务会自动向上寻找可用端口，最多尝试 10 个，并打印实际监听的地址。
服务默认只监听 127.0.0.1 且没有鉴权，还能在本机安装、卸载和启动程序，请不要将其暴露到不受信任的网络。

## 使用多阶段构建
你想要在 Docker 构建中下载工具吗？这个很容易的，请查看下面的例子：

```dockerfile
FROM ghcr.io/linuxsuren/hd:v0.0.42 as downloader
RUN hd install kubesphere-sigs/ks@v0.0.50

FROM alpine:3.10
COPY --from=downloader /usr/local/bin/ks /usr/local/bin/ks
CMD ["ks"]
```
