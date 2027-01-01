**English** · [繁體中文](README.zh-TW.md) · [简体中文](README.zh-CN.md)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/hero-en-dark.png">
  <img src="docs/images/hero-en-light.png" alt="The Dixi logo winking, next to the Your voice page of the app">
</picture>

# Dixi

Dixi reads your own chat history, works out how you actually talk, and turns that into a `SKILL.md` that lets an AI write the way you do.

It is a native desktop app for Windows and Linux. Your chat history is read, stored and analysed on your own computer. Nothing is sent to an AI until you agree, and then only selected material goes out, through an AI command-line tool that you have installed and signed in to yourself.

The interface is available in English, Simplified Chinese and Traditional Chinese (it follows your system language, or pick one in Settings). The analysis is built mainly around Chinese-language chats.

**[⬇ Download the latest version](https://github.com/sao-coding/dixi/releases/latest)**: pick `windows-amd64-portable.zip` for Windows or `linux-amd64-portable.tar.gz` for Linux. Nothing to install; see [Download and use](#download-and-use).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/habits-en-dark.png">
  <img src="docs/images/habits-en-light.png" alt="The Words tab of Your voice, comparing how often you and others use each habit">
</picture>

## What it does

### Shows you how you talk

- The **Your voice** page has five tabs: Overview, Words, Pace, Changes and People.
- Message length, sentence endings, opening words, emoji, laughter, how often you send several messages in a row, and how quickly you reply, each compared with the people you talk to.
- Words you have picked up recently, words you have dropped, and how your typing habits and active hours have changed over the years.
- How you talk differently to different people. Every point on a chart opens the actual message and the conversation around it.
- On the People tab: who types like you, and where the similarities and differences are.

### Makes a voice file

- Dixi picks real conversations, sends them with your statistics to the AI, and gets back a `SKILL.md`. Rules in the file are tied to the numbers or conversations they come from.
- It then tests the result on conversations the AI has not seen and revises it if it does not sound like you.
- On the **AI me** page you can chat with the AI version of yourself and correct its replies. **Which one is me?** is a guessing game: which line did you really write?
- The **Your skill file** page keeps every version, so you can go back.
- You can export `SKILL.md`, a Claude skill folder, a plain system prompt for any chatbot, or a fine-tuning dataset.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/chat-en-dark.png">
  <img src="docs/images/chat-en-light.png" alt="Chatting with the AI version of yourself; one reply has been corrected and is listed under What you’ve taught it">
</picture>

### Writes in your voice

- Switch the **AI me** page to **Ghostwrite**. Tell it what you want to say and where it will be posted: Threads, Instagram, Facebook, a blog, Medium, a README, or something else. You can attach text files or paste links to public pages.
- If there is too little to work with, it asks you a few questions first. After writing, it checks for phrasing that reads as machine-written and rewrites only those sentences.
- Blind test: a generic AI and Dixi each write a piece on the same topic, and you pick the one that sounds more like you.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/write-en-dark.png">
  <img src="docs/images/write-en-light.png" alt="The ghostwriting page asking a few questions before it writes">
</picture>

### Looks back

- The **Recap** page: your busiest day, your latest night, who you talked to most, and words you only started using in that period. Switch between **Year** and **Month**; months are picked from a month grid.
- Narrow a recap to **All chats**, one app, a group or channel, or a one-on-one chat.
- **Save as image** turns the year or month you are viewing into a long image.
- **Find messages**: search every message, jump to a date, and read the whole conversation.
- A history with one person: the first message, the liveliest month, the longest silence, who usually starts.
- Group chats and Discord servers have their own pages: who talks most, who stays up latest, who gets replies, which topics went unanswered.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/year-en-dark.png">
  <img src="docs/images/year-en-light.png" alt="The year review page with a calendar of daily messages">
</picture>

## Supported chat history

| Source | What to import | Notes |
| --- | --- | --- |
| Instagram | JSON export (zip or folder) | |
| Messenger | JSON export (zip or folder) | Contains only messages from before end-to-end encryption |
| Messenger encrypted chats | Separate zip download | |
| Discord | DiscordChatExporter JSON | Includes what others said. Read the warning below |
| Discord | Official data package (`package.zip`) | Only your own messages |
| LINE | Chat history `.txt`, one file per chat | |
| Other platforms | [`dixi-chat`](docs/format.md) or ChatLab files | For anything else, such as WeChat or QQ, converted by other tools |

Drag the files or folders into the window. Dixi also looks in your Downloads folder for exports it recognises. Importing the same files again does not create duplicate messages. The **How do I get them?** button in the app walks through each platform and opens the relevant pages.

### Instagram and Messenger

1. Open Meta's Accounts Center; both apps are managed there.
2. Choose *Your information and permissions*, then *Export your information*.
3. Select *Messages* only, format **JSON**, date range *All time*.
4. Wait for the notification, then download the file.

### Messenger encrypted chats

These need a separate download. Go to `https://www.facebook.com/secure_storage/dyi`, press the download button and keep the page open until the zip has been saved.

### Discord

**Official data package (no risk to your account).** In Discord, open *User Settings* → *Data & Privacy* → *Request your data*, and tick only *Account* and *Messages*. It can take up to 30 days to arrive. Import `package.zip` without unpacking it. It contains nothing other people said, so it is used for your vocabulary and message counts, not for reply behaviour.

**DiscordChatExporter (includes the other side).** [DiscordChatExporter](https://github.com/Tyrrrz/DiscordChatExporter) is a third-party tool. **Using it with a personal account violates Discord's terms of service and can get the account banned; decide for yourself.** Export as JSON with no date filter into one folder. Your login token is as sensitive as a password; Dixi never asks for it.

### LINE

On your phone, open a chat, go to its menu → *Settings* → *Export chat history*, and get the `.txt` file onto your computer without renaming it. Repeat for each chat. The desktop app's *Save chat* only saves what is currently loaded, and LINE's backup feature cannot be read.

## Download and use

Dixi is portable. There is nothing to install and no account to create.

1. Open the [latest release page](https://github.com/sao-coding/dixi/releases/latest), scroll down to **Assets** and click the file name:
   - Windows: `dixi-<version>-windows-amd64-portable.zip`
   - Linux: `dixi-<version>-linux-amd64-portable.tar.gz`
   - The `SHA256SUMS` files are for checking the download is intact. Most people can skip them.
2. Right-click the downloaded file and choose **Extract All**. Put it somewhere you can write to, such as the desktop or a USB drive. Do not put it under `Program Files`.
3. Run `Dixi.exe` (Windows) or `dixi` (Linux) in that folder.
4. If Windows shows a blue "Windows protected your PC" screen, click **More info**, then **Run anyway**. This appears because the app does not yet have a paid code-signing certificate; it is not a virus warning.

Everything Dixi keeps (database, settings, voice files, logs) lives in a `Dixi-data` folder next to the program. To move to another computer, take the whole folder. To remove Dixi, delete it. Sign-ins for the AI tools belong to those tools and do not travel with the folder.

Dixi is developed and tested on Windows 10. The Linux build has not yet been tested on a real Linux machine.

## AI backend

Dixi does not include a model and does not ask for an API key. It drives one of these command-line tools, using your own account and quota:

| Tool | Command | Content goes to |
| --- | --- | --- |
| Antigravity CLI | `agy` | Google |
| Claude Code CLI | `claude` | Anthropic |

Install one and sign in to it, then choose it on Dixi's **Settings** page. Statistics, search and reviews work without either. Claude Code is started with its tools turned off and without your own Claude settings or plugins.

## Privacy

**What stays on your computer.** Importing, statistics, search and reviews are all done locally. The database is not encrypted, so treat `Dixi-data` as you would the original chat exports.

**What is sent to the AI, and when.**

- Building a voice file sends your statistics, a selection of conversations, some longer passages you wrote yourself, and any corrections you made. Dixi asks first, and you can read the exact text before it goes.
- Checking the result and the guessing game send further conversations.
- Chatting and ghostwriting send the voice file and whatever you type or attach.
- **Use past replies while chatting** (in **Settings**) sends additional conversations. It is off by default.

**How it is filtered.**

- Conversations picked from your history are skipped if they contain contact details such as phone numbers or long numbers, links, email addresses, @handles or street addresses. Names and sensitive topics are not filtered automatically; mark anything you want kept out yourself.
- The other person is not named, and group members are labelled with placeholders. If you have tagged someone's relationship (friend, family and so on), that tag is included.
- You can add your own words to mask. They are replaced with placeholders in everything sent to the AI and in exported voice files.
- People you mark as private are never analysed or sent.

**What the filtering cannot do.** These are pattern rules, so nicknames and other identifying details can slip through. Text you type or attach yourself is only subject to the words you chose to mask. Check the preview if it matters.

**Other network use.** When you paste a link for ghostwriting, Dixi fetches that public page itself. Once a day it asks GitHub whether a newer version exists. Only the version number and release notes are read, and none of your data is sent. If there is one, Dixi asks whether to open the download page.

**Exports.** Exporting your chat history (`dixi-chat` or ChatLab) writes the full, unmasked and unencrypted messages. Share images for a person, group or server show real names unless you tick **Hide names**; year and month recap images hide other people's and group names unless you tick **Show people’s and group names**.

If you build a voice file for someone other than yourself, get their consent first. The result states whose voice it is.

## Limitations

- Analysis is designed mainly for Chinese-language chats. Results for other languages will be poorer.
- The interface is in English, Simplified Chinese and Traditional Chinese. Analysis rules, AI prompts and `SKILL.md` stay in Chinese.
- A voice file needs at least 10 usable conversations, and statistics from a small number of messages are only indicative.
- No direct import of Telegram or WhatsApp exports, or of HTML exports. Use `dixi-chat` or ChatLab files.
- Voice messages are not transcribed and images are not read.
- Windows and Linux only. No macOS, web or mobile version.

## Command line

`dixi-cli` ships next to the app and uses the same `Dixi-data` folder (`--data <folder>` picks another). Close the window before running commands that change data. Its messages are in Traditional Chinese.

```
dixi-cli import <export> --dry-run    preview what is inside
dixi-cli import <export>
dixi-cli me                           see or set which account is you on each platform
dixi-cli skill --preview              see what would be sent
dixi-cli skill --out ./out
dixi-cli help                         all commands
```

If Dixi cannot tell which account is you on a platform, that platform is left out of the analysis. Set it with `dixi-cli me <source> <name or ID>` (for example `dixi-cli me discord Alex`), or add `--me <name or ID>` to commands such as `import`, `analyze`, `skill` and `ghost`. `--me` also accepts `source=name`, with commas between several. The choice is saved, except with `import --dry-run`, which only previews it.

## Building from source

You need Go 1.27. The UI is built with [MyGo](https://github.com/egoist/mygo), which is pinned in `go.mod`.

```
go test ./...
go run .                                                  set TONE_DATA to use a separate data folder
go tool mygo build -platform windows/amd64,linux/amd64    output goes to build/
```

Related documents: [chat format](docs/format.md), [releasing](docs/release.md) (both in Traditional Chinese).

## Fonts

- Noto Sans TC (`assets/NotoSansTC.ttf`): SIL Open Font License, see `assets/OFL.txt`.
- `assets/emoji/DixiEmoji.ttf` (Windows only, for newer emoji that Windows 10 cannot draw): artwork from [Twemoji](https://github.com/jdecked/twemoji) (CC-BY 4.0), font taken from [reupen/colour-fonts](https://github.com/reupen/colour-fonts) and subsetted. See `assets/emoji/LICENSE.txt`.

Copies of the licences are in `resources/licenses/` and ship with the app.

## License

Dixi is licensed under the [GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0).
