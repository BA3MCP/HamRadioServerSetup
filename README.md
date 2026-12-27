# HamRadioServerSetup

装一台服务端最烦的不是下载，是记不住：到底下哪个 jar、loader 用哪个版本、`eula` 在哪改、`start.bat` 里 `-Xmx` 写多少。这个工具把这些问一遍，然后自己做完了。

- **版本自己读**：从 Mojang 官方清单拉 26.x 正式版与快照
- **Mod 一步到位**：勾一下就取 HamRadio 最新发布和配套 Fabric API，装完直接进 `mods/`
- **装完就能跑**：`start.bat`、`server.properties`、`eula.txt`、`mods/` 全部写好，双击开服

## 作用

* Minecraft 版本：正式版 + 快照，列表来自 Mojang 官方清单。
* 加载器：原版、Fabric（可选 loader 版本）。Quilt / Forge / NeoForge 也列在下拉里，但标了不可用和原因。
* Mod：勾一下就从 GitHub 拉 HamRadio 最新发布，配上满足要求的 Fabric API，装完直接进 `mods/`。
* 顺带复制一份 `HamRadioPanel.exe` 进服务端目录，装完就能在浏览器里管服务器。

## 适配判断

工具把 HamRadio 的 jar 下载下来，读里面 `fabric.mod.json` 的 `depends`：Minecraft、Fabric Loader、Java、Fabric API 的范围逐条对比当前选择，任何一条不满足就把勾选框置灰并写明原因（例如「只支持 Minecraft \~26.2，当前选的是 26.3」）。jar 里自带的依赖（`META-INF/jars`）不会误报成缺失。

## 操作

1. 双击 `HamRadioServerSetup.exe`，浏览器打开 `http://127.0.0.1:8630`。
2. 选安装目录 → 选版本 → 选加载器 → 填端口、内存 → 点「开始安装」。
3. 装完点「打开安装目录」，双击 `双击我.bat` 开服，或双击 `HamRadioPanel.exe` 在面板里管。

细节和排错见 `使用说明.md`。

## 产物

```
服务端目录/
├─ server.jar 或 fabric-server-launch.jar
├─ eula.txt
├─ server.properties
├─ start.bat          启动脚本（面板直接用它）
├─ 双击我.bat         带窗口、退出后暂停
├─ 安装记录.txt
└─ mods/
```

## 说明

* 只面向 Windows 10/11 x64。
* 不会替你装 Java，只做检查并告诉你差哪个版本。
* Forge / NeoForge / Quilt 不做，原因写在 `使用说明.md`。

