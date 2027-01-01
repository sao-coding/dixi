# 發新版

Dixi 是免安裝版：Windows 發 zip，Linux 發 tar.gz，解開後直接執行，資料放在旁邊的 `Dixi-data`。不發安裝程式（解除安裝會連 `Dixi-data` 一起刪掉）。

## 自動檢查（CI）

`.github/workflows/ci.yml`：推到 `main` 或開 PR 時執行。

- Ubuntu：`go build`、`go vet`、`go tool mygo vet .`、`gofmt`、交叉編譯 Windows，跑 `internal`、`cmd`、`tools` 的測試。
- Windows：`go test ./...`，包含畫面測試。

## 發布（Release）

用 release-please，跟 changeset 一樣是「一直開著的發版 PR」。

1. commit 用 Conventional Commits 英文寫：`feat:` 升次版號、`fix:` 升修訂號（1.0 以前破壞性變更也只升次版號）。`chore`、`test`、`ci` 不會寫進改版紀錄。
2. 每次合併進 `main`，`.github/workflows/release-please.yml` 就更新那個發版 PR：改 `mygo.json` 的 `version`、`.release-please-manifest.json`，照 commit 寫 `CHANGELOG.md`。不要手改 CHANGELOG。
3. 要發版時合併發版 PR。release-please 會打標籤、建 Release，接著呼叫 `release.yml` 打包。
4. `release.yml` 也可以手動執行（Actions → Release → Run workflow，填標籤），或推 `v*` 標籤觸發，標籤要跟 `mygo.json` 的版本一樣（不一樣會直接失敗）。

打包時流程會先確認有 Release（沒有就建草稿），再同時打包 Windows、Linux，上傳：

- `dixi-<版本>-windows-amd64-portable.zip`
- `dixi-<版本>-linux-amd64-portable.tar.gz`
- 各自的 `SHA256SUMS-*.txt`

壓縮檔裡是 `Dixi/` 資料夾：主程式、`dixi-cli`、`dixi-voice-bin/`（匯出資料夾附帶的小程式）、授權檔和三份 README。

兩個平台都上傳成功後自動發布。任一平台失敗就停在草稿，可以在 Actions 重跑失敗的工作，成功後會接著發布。

## 自動更新（還沒開）

目前沒有自動更新。要開的話：

1. `go tool mygo keygen` 產生簽章金鑰。私鑰放密碼管理器和 repo 的 secret `MYGO_UPDATER_PRIVATE_KEY`，不要放進 repo。
2. 在 `mygo.json` 加 `"updates": {"publicKey": "公鑰", "github": "帳號/repo"}`。
3. 發布流程改成用 `go tool mygo build ... -upload` 上傳更新檔。換檔時 MyGo 只換它自己裝的檔案，`Dixi-data` 會留著，但要先實測。
