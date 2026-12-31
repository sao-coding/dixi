# 發新版

Dixi 是免安裝版：Windows 發 zip，Linux 發 tar.gz，解開後直接執行，資料放在旁邊的 `Dixi-data`。不發安裝程式（解除安裝會連 `Dixi-data` 一起刪掉）。

## 自動檢查（CI）

`.github/workflows/ci.yml`：推到 `main` 或開 PR 時執行。

- Ubuntu：`go build`、`go vet`、`go tool mygo vet .`、`gofmt`、交叉編譯 Windows，跑 `internal`、`cmd`、`tools` 的測試。
- Windows：`go test ./...`，包含畫面測試。

## 發布（Release）

`.github/workflows/release.yml`：推 `v*` 標籤時執行。

1. 改 `mygo.json` 的 `version`，commit。改了什麼寫在 GitHub Releases，用英文，不另外放改版紀錄檔。
2. 打標籤並推上去，標籤要跟 `mygo.json` 的版本一樣（不一樣會直接失敗）：

   ```sh
   git tag v0.1.0
   git push origin v0.1.0
   ```

3. 流程會先建一份草稿 Release，再同時打包 Windows、Linux，上傳：
   - `dixi-<版本>-windows-amd64-portable.zip`
   - `dixi-<版本>-linux-amd64-portable.tar.gz`
   - 各自的 `SHA256SUMS-*.txt`

   壓縮檔裡是 `Dixi/` 資料夾：主程式、`dixi-cli`、`dixi-voice-bin/`（匯出資料夾附帶的小程式）、授權檔和三份 README。
4. 兩個平台都上傳成功後自動發布。任一平台失敗就停在草稿，可以在 Actions 重跑失敗的工作，成功後會接著發布。

## 自動更新（還沒開）

目前沒有自動更新。要開的話：

1. `go tool mygo keygen` 產生簽章金鑰。私鑰放密碼管理器和 repo 的 secret `MYGO_UPDATER_PRIVATE_KEY`，不要放進 repo。
2. 在 `mygo.json` 加 `"updates": {"publicKey": "公鑰", "github": "帳號/repo"}`。
3. 發布流程改成用 `go tool mygo build ... -upload` 上傳更新檔。換檔時 MyGo 只換它自己裝的檔案，`Dixi-data` 會留著，但要先實測。
