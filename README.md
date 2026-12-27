# HamRadioServerSetup 2.0.0 使用说明

## 一 功能

1. 在一个空目录里装出能直接开的 Fabric 服务端：`fabric-server-launch.jar`、`start.bat`、`server.properties`、`eula.txt`。
2. 自动找 Java，够版本才继续。
3. 自动从 GitHub 拿最新 HamRadio，从 Modrinth 拿对应版本的 Fabric API，放进 `mods/`。
4. 装之前先读 HamRadio 的 `fabric.mod.json`，逐条比 `minecraft`、`fabricloader`、`java`、`fabric-api` 的依赖声明，不适配就把勾选置灰，并在条目里写「（不可用：原因）」。
5. 可以把面板 exe 一起复制进目录。

## 二 用法

### 2.1 选目录

点「浏览…」选一个目录，默认是 exe 同级的 `server`。目录非空时会先问一句，确认后覆盖写入；勾了「目录非空也继续」就不问。

### 2.2 版本与加载器

* Minecraft 版本下拉：来自 Mojang 版本清单，只列正式版，默认选 26.2。
* 加载器：只 Fabric 可选，Quilt、Forge、NeoForge 三个单选按钮直接置灰，写括号「不可用」。
* 加载器版本：选中 MC 版本后从 `meta.fabricmc.net` 拉对应列表，默认最新。

### 2.3 HamRadio 与 Fabric API

* HamRadio 下拉显示 `版本（tag）`，适配就正常显示，不适配写成 `版本（不可用：只支持 Minecraft 1.21.1，当前选的是 26.2）` 这种句子，同时把「安装 HamRadio」勾选框灰掉。
* Fabric API 下拉列出该 MC 版本在 Modrinth 上的全部构件版本，勾选即装。
* 顶部状态行显示找到的 Java 版本与路径，找不到就写「未找到 Java」。

### 2.4 内存与端口

* 内存下限默认 1024 MB，上限默认 2048 MB，都会写进 `start.bat` 的 `-Xms` / `-Xmx`。
* 端口默认 25570。装之前会探一下端口占用，被占只提示，不拦。
* 「同时把面板 exe 复制进目录」：同目录有 `HamRadioPanel.exe` 就一起复制过去。

### 2.5 安装

点「开始安装」，进度条和日志实时走：检查目录、读版本信息、找 Java、下载服务端、装 Fabric、装模组、写配置、完成。出错会在日志里写原因并停住，不会留下半成品就报成功。

装完会问要不要打开目录。开服双击 `start.bat`。

## 三 判定规则

1. 兼容性只认 jar 里 `fabric.mod.json` 的 `depends`，不按版本号猜，也不按发布说明猜。范围写法（`>=`、`=x.y.z`、`\~x.y`）按 Fabric 的语义比对。
2. 服务端 jar 与 Fabric 安装器来自官方源：`piston-meta.mojang.com`、`services.gradle.org`、`meta.fabricmc.net`。
3. HamRadio 取自 GitHub Releases 的最新正式版，下载后校验文件大小，并缓存到 exe 同级缓存目录，重装不重复下。
4. Fabric API 取自 Modrinth，按 `game\_versions` 过滤，取与当前 MC 匹配的第一个构件。
5. 加载器不是 Fabric 时，HamRadio 一律视为不可用并置灰，因为 HamRadio 只有 Fabric 构件。

## 四 产物

装完目录里应该有：

* `fabric-server-launch.jar`（加载器入口）
* `start.bat`（带 `chcp 65001`、`-Xms/-Xmx`、`nogui`）
* `server.properties`（端口、motd、`online-mode`、`enable-rcon=false` 等已写好）
* `eula.txt`（`eula=true`）
* `mods/`（按勾选放入 HamRadio、Fabric API）
* 可选：`HamRadioPanel.exe`

## 五 限制

1. 本版在 Linux 上交叉编译，只验证了 `go build` 通过，没有在真实 Windows 上点过界面。
2. 需要联网：Mojang 版本清单、meta.fabricmc.net、GitHub、Modrinth 任一不通，对应下拉就是空的，日志会写失败原因。
3. 只装 Fabric。Quilt / Forge / NeoForge 的入口按钮是灰的，不做兼容处理。
4. 界面不提供 `motd`、最大人数、正版验证的编辑，用默认值（`HamRadio 服务器`、20 人、`online-mode=true`）；要改就直接改 `server.properties` 或打开面板的「属性」页。
5. Java 只找本机已装的，不代下载。

## 六 构建

```bash
cd src
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o HamRadioServerSetup.exe .
```

Go 1.23 及以上，零外部依赖。

## 七 变更

相对 1.1.0：

* 去掉本地 HTTP 服务（8630）与浏览器界面，改成原生窗口。
* 加载器从下拉框改成单选按钮，Quilt / Forge / NeoForge 真正置灰而不是只写文字。
* HamRadio 条目直接带「不可用：原因」，勾选框随之置灰。
* 进度条与日志在同一窗口里实时刷新。
* 版本号 2.0.0。

