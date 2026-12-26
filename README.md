[![Gitpod ready-to-code](https://img.shields.io/badge/Gitpod-ready--to--code-blue?logo=gitpod)](https://gitpod.io/#https://github.com/LinuxSuRen/http-downloader)
[![](https://goreportcard.com/badge/linuxsuren/http-downloader)](https://goreportcard.com/report/linuxsuren/github-go)
[![](http://img.shields.io/badge/godoc-reference-5272B4.svg?style=flat-square)](https://godoc.org/github.com/linuxsuren/http-downloader)
[![Codacy Badge](https://app.codacy.com/project/badge/Grade/7cc20ea84e0543068c320e471bde560e)](https://app.codacy.com/gh/LinuxSuRen/http-downloader/dashboard?utm_source=gh&utm_medium=referral&utm_content=&utm_campaign=Badge_grade)
[![Codacy Badge](https://app.codacy.com/project/badge/Coverage/7cc20ea84e0543068c320e471bde560e)](https://app.codacy.com/gh/LinuxSuRen/http-downloader/dashboard?utm_source=gh&utm_medium=referral&utm_content=&utm_campaign=Badge_coverage)
[![codecov](https://codecov.io/gh/LinuxSuRen/http-downloader/branch/master/graph/badge.svg?token=Ntc8z2iEQ2)](https://codecov.io/gh/LinuxSuRen/http-downloader)
[![Contributors](https://img.shields.io/github/contributors/linuxsuren/http-downloader.svg)](https://github.com/linuxsuren/github-go/graphs/contributors)
[![GitHub release](https://img.shields.io/github/release/linuxsuren/http-downloader.svg?label=release)](https://github.com/linuxsuren/github-go/releases/latest)
![GitHub All Releases](https://img.shields.io/github/downloads/linuxsuren/http-downloader/total)
[![LinuxSuRen/open-source-best-practice](https://img.shields.io/static/v1?label=OSBP&message=%E5%BC%80%E6%BA%90%E6%9C%80%E4%BD%B3%E5%AE%9E%E8%B7%B5&color=blue)](https://github.com/LinuxSuRen/open-source-best-practice)

<p align="center"><img src="docs/logo.svg" width="120" alt="http-downloader logo"></p>

# Get started
`hd` is a HTTP download tool.

Install it via: `brew install linuxsuren/linuxsuren/hd`

Or download it directly (for Linux):
```
curl https://linuxsuren.github.io/tools/install.sh|bash
```

Or download it via proxy:
```
curl https://gitee.com/linuxsuren/tools/raw/master/install-zh.sh|bash
```

for Windows users (you might need to add this program into the Windows Defence exclude list):
```
winget install 'HTTP downloader'
```

Want to go through the code? [GitPod](https://gitpod.io/#https://github.com/linuxsuren/http-downloader) definitely can help you.

# Usage

## Download
```shell
hd get https://github.com/jenkins-zh/jenkins-cli/releases/latest/download/mde-linux-amd64.tar.gz --thread 6
```

Or use a simple way instead of typing the whole URL:

```shell
hd get mde
```

Or you might want to download a pre-released binary package from GitHub:

```shell
hd get --pre ks
```

### Private GitHub releases

Set `GH_TOKEN` or `GITHUB_TOKEN` (in that order of precedence) to a token with
**Contents: read** access to the repository. For example, with GitHub CLI signed in:

```shell
GH_TOKEN="$(gh auth token)" hd get https://github.com/OWNER/REPO/releases/download/v1.0.0/tool.zip
GH_TOKEN="$(gh auth token)" hd get https://github.com/OWNER/REPO/releases/latest/download/tool.zip
```

This also works for version lookup, `hd install` and `hd upgrade`. With a token,
GitHub release downloads use the GitHub API directly, bypassing download mirrors.
Without an explicit token, the CLI first tries anonymous access, including any
configured download mirror. If a GitHub release asset or version lookup returns
404, hd runs `gh auth token --hostname github.com` and retries directly through
the GitHub API if signed in. Otherwise the original 404 is preserved. To avoid
sending even the initial request to a mirror, set a token as shown above.
`hd web` never looks up local gh credentials. Only run it with an explicit token
if you trust everyone who can access the console.

## Install
You can also install a package from GitHub:

```shell
#!title: Install mde with specific threads
hd install mde -t 6
```

or install by a category name:

```shell
hd install --category security
```

## Search
hd can download or install via the format of `$org/$repo`. If you find that it's not working. It might because of there's 
no record in [hd-home](https://github.com/LinuxSuRen/hd-home). You're welcome to help us to maintain it.

When you first run it, please init via: `hd fetch`

then you can search it by a keyword: `hd search jenkins`

## Manage the installed tools
Every tool installed via `hd install` is recorded into `~/.config/hd-installed.yaml`. You can manage them with the following commands:

List the installed tools (support table and json output):

```shell
hd list
hd list -o json
```

Remove the installed tools (delete the binaries and the record):

```shell
hd remove jcli
hd remove jcli --keep-record
```

Upgrade the installed tools to the latest version:

```shell
hd upgrade
hd upgrade jcli
```

Run an installed tool as a systemd service, the unit lives in the user
manager by default (`~/.config/systemd/user/hd-<tool>.service`, no sudo):

```shell
hd service add jcli --command "server --port 8080"
hd service list           # user services added by hd, including stopped ones
hd service list --system  # system services added by hd
hd service status jcli
hd service remove jcli
```

For programs installed outside hd, use a name on `PATH` or an absolute path:
`hd service add compose-installer` and `hd service add /usr/local/bin/compose-installer`
both create the same unit. Check it with `hd service status compose-installer`.
For external programs, `--command` only affects the unit. Only hd-managed tools
registered by name also save it for the web console. Add `--system` to install into
`/etc/systemd/system` with sudo.

## Web console
Use the browser as the central entry of your tools:

```shell
hd web
```

Then open http://127.0.0.1:8080, you can:

* see all the tools in one list, installed and not-installed ones together, the green badge tells them apart and the list sorts by name in both directions
* search the packages or browse them by category, shown as a table or as cards
* install a package with any release version, which also covers upgrades and downgrades
* pick a GitHub acceleration proxy for the downloads, the candidates come from your hd config and from hd-home, a custom address also works
* open an installed tool in a new terminal window
* open the link of a web tool directly, packages can declare their entry link with the `homepage` field in [hd-home](https://github.com/LinuxSuRen/hd-home)

The install/upgrade logs are streamed into the page.

Use `--port` to change the port and `--listen` to change the binding address. If the port is already in use, the server moves to the next free one automatically, up to ten ports, and prints the address it actually listens on. The server binds to 127.0.0.1 by default; it has no authentication and it can install, remove and launch programs on this machine, please do not expose it to an untrusted network.

## Use multi-stage builds
Do you want to download tools in the Docker builds? It's pretty easy. Please see the following example:

```dockerfile
FROM ghcr.io/linuxsuren/hd:v0.0.42 as downloader
RUN hd install kubesphere-sigs/ks@v0.0.50

FROM alpine:3.10
COPY --from=downloader /usr/local/bin/ks /usr/local/bin/ks
CMD ["ks"]
```

## As a library
You can import it from `github.com/linuxsuren/http-downloader/pkg/installer`, then put the following code to your CLI. 
It can help you to download desired tools:

```go
is := installer.Installer{
    Provider: "github",
}
if err = is.CheckDepAndInstall(map[string]string{
    "ks": "linuxsuren/ks",
    "kk": "kubekey",
}); err != nil {
    return
}
```

## Install other services
It supports to install other services, for example: `bitbucket`.

```shell
hd install bitbucket
```

# Features
* go library for HTTP
* multi-thread
* continuously (TODO)
* GitHub release asset friendly

## Release

This project can be released via [linuxsuren-versions](https://github.com/linuxsuren/linuxsuren-versions).

![Visitor Count](https://profile-counter.glitch.me/{http-downloader}/count.svg)
