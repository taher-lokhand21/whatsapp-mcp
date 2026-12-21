# WhatsApp MCP Server

This is a Model Context Protocol (MCP) server for WhatsApp.

With this you can search and read your personal Whatsapp messages (including images, videos, documents, and audio messages), search your contacts and send messages to either individuals or groups. You can also send media files including images, videos, documents, and audio messages.

It connects to your **personal WhatsApp account** directly via the Whatsapp web multidevice API (using the [whatsmeow](https://github.com/tulir/whatsmeow) library). All your messages are stored locally in a SQLite database and only sent to an LLM (such as Claude) when the agent accesses them through tools (which you control).

Here's an example of what you can do when it's connected to Claude.

![WhatsApp MCP](./example-use.png)

> To get updates on this and other projects I work on [enter your email here](https://docs.google.com/forms/d/1rTF9wMBTN0vPfzWuQa2BjfGKdKIpTbyeKxhPMcEzgyI/preview)

> *Caution:* as with many MCP servers, the WhatsApp MCP is subject to [the lethal trifecta](https://simonwillison.net/2025/Jun/16/the-lethal-trifecta/). This means that project injection could lead to private data exfiltration.

## About this fork

This is a maintained fork of [lharries/whatsapp-mcp](https://github.com/lharries/whatsapp-mcp), which has had no commits since July 2025. Its pinned whatsmeow version is now refused by WhatsApp with "Client outdated (405)". The fork is the bridge behind an always-on personal WhatsApp agent running on a spare MacBook, and every change here came out of running it daily. The full list is in [CHANGELOG.md](./CHANGELOG.md). The main ones:

- **Works with current WhatsApp.** whatsmeow is updated (fixes the 405), documents arrive with their real file name instead of "Untitled", and media downloads keep WhatsApp's signed URL.
- **Locked-down API.** The bridge used to accept unauthenticated requests on every network interface, so anyone on the same Wi-Fi could send messages from your account. It now listens on 127.0.0.1 only, requires a bearer token it generates on first run, and refuses requests from web browsers. The bundled MCP server picks the token up automatically.
- **Stores more of each message.** Event cards, polls, edits and media captions used to be dropped silently. Replies now record which message they quote.
- **New endpoints** for reactions, on-demand history backfill and group management.
- **Headless pairing.** The QR code is also written to `store/qr.png`, so a machine with no screen can be paired by sending yourself the picture.
- **Prebuilt binaries** for macOS, Linux and Windows on the [Releases](../../releases) page.

> **Account risk:** WhatsApp's terms don't allow unofficial clients, and this bridge is one. Meta can ban a number for using it, and nothing in this code prevents that. Decide which number you link with that in mind.

> **Breaking change for other clients:** anything that calls the bridge's REST API directly must now send `Authorization: Bearer <token>`, where the token is the contents of `store/api-token`.

## Installation

### Prerequisites

- Go
- Python 3.6+
- Anthropic Claude Desktop app (or Cursor)
- UV (Python package manager), install with `curl -LsSf https://astral.sh/uv/install.sh | sh`
- FFmpeg (_optional_) - Only needed for audio messages. If you want to send audio files as playable WhatsApp voice messages, they must be in `.ogg` Opus format. With FFmpeg installed, the MCP server will automatically convert non-Opus audio files. Without FFmpeg, you can still send raw audio files using the `send_file` tool.

### Steps

1. **Clone this repository**

   ```bash
   git clone https://github.com/taher-lokhand21/whatsapp-mcp.git
   cd whatsapp-mcp
   ```

2. **Run the WhatsApp bridge**

   Navigate to the whatsapp-bridge directory and run the Go application:

   ```bash
   cd whatsapp-bridge
   go run .
   ```

   (`go run main.go` no longer works, because the bridge is now split across several files.)

   To skip installing Go, download the binary for your machine from [Releases](../../releases), put it in the `whatsapp-bridge` folder and run `./whatsapp-bridge`. On a Mac, a binary downloaded through a browser is quarantined by Gatekeeper; clear that with `xattr -d com.apple.quarantine whatsapp-bridge`, or download it with `curl` instead.

   The first time you run it, you will be prompted to scan a QR code. Scan the QR code with your WhatsApp mobile app (Settings > Linked Devices > Link a device) to authenticate. The same code is saved to `store/qr.png` while pairing is pending. It expires after about a minute; restart the bridge for a fresh one.

   After approximately 20 days, you will might need to re-authenticate.

3. **Connect to the MCP server**

   Copy the below json with the appropriate {{PATH}} values:

   ```json
   {
     "mcpServers": {
       "whatsapp": {
         "command": "{{PATH_TO_UV}}", // Run `which uv` and place the output here
         "args": [
           "--directory",
           "{{PATH_TO_SRC}}/whatsapp-mcp/whatsapp-mcp-server", // cd into the repo, run `pwd` and enter the output here + "/whatsapp-mcp-server"
           "run",
           "main.py"
         ]
       }
     }
   }
   ```

   For **Claude**, save this as `claude_desktop_config.json` in your Claude Desktop configuration directory at:

   ```
   ~/Library/Application Support/Claude/claude_desktop_config.json
   ```

   For **Cursor**, save this as `mcp.json` in your Cursor configuration directory at:

   ```
   ~/.cursor/mcp.json
   ```

4. **Restart Claude Desktop / Cursor**

   Open Claude Desktop and you should now see WhatsApp as an available integration.

   Or restart Cursor.

### Windows Compatibility

If you're running this project on Windows, be aware that `go-sqlite3` requires **CGO to be enabled** in order to compile and work properly. By default, **CGO is disabled on Windows**, so you need to explicitly enable it and have a C compiler installed.

#### Steps to get it working:

1. **Install a C compiler**  
   We recommend using [MSYS2](https://www.msys2.org/) to install a C compiler for Windows. After installing MSYS2, make sure to add the `ucrt64\bin` folder to your `PATH`.  
   → A step-by-step guide is available [here](https://code.visualstudio.com/docs/cpp/config-mingw).

2. **Enable CGO and run the app**

   ```bash
   cd whatsapp-bridge
   go env -w CGO_ENABLED=1
   go run .
   ```

   Or skip both steps and download `whatsapp-bridge-windows-amd64.zip` from [Releases](../../releases).

Without this setup, you'll likely run into errors like:

> `Binary was compiled with 'CGO_ENABLED=0', go-sqlite3 requires cgo to work.`

## Architecture Overview

This application consists of two main components:

1. **Go WhatsApp Bridge** (`whatsapp-bridge/`): A Go application that connects to WhatsApp's web API, handles authentication via QR code, and stores message history in SQLite. It serves as the bridge between WhatsApp and the MCP server.

2. **Python MCP Server** (`whatsapp-mcp-server/`): A Python server implementing the Model Context Protocol (MCP), which provides standardized tools for Claude to interact with WhatsApp data and send/receive messages.

### Data Storage

- All message history is stored in a SQLite database in the `store/` folder inside the directory the bridge runs from (`whatsapp-bridge/store/` if you follow the steps above)
- `store/` also holds the WhatsApp session (`whatsapp.db`) and the API token (`api-token`). The folder is created with mode 0700 and the files with 0600
- If you run the bridge from another folder (for example as a launchd or systemd service), set `WHATSAPP_STORE_DIR` for the MCP server to that folder's `store` path. `WHATSAPP_DB_PATH` overrides just the database file and `WHATSAPP_API_URL` the bridge address (default `http://127.0.0.1:8080/api`)
- The database maintains tables for chats and messages
- Messages are indexed for efficient searching and retrieval

## Usage

Once connected, you can interact with your WhatsApp contacts through Claude, leveraging Claude's AI capabilities in your WhatsApp conversations.

### MCP Tools

Claude can access the following tools to interact with WhatsApp:

- **search_contacts**: Search for contacts by name or phone number
- **list_messages**: Retrieve messages with optional filters and context
- **list_chats**: List available chats with metadata
- **get_chat**: Get information about a specific chat
- **get_direct_chat_by_contact**: Find a direct chat with a specific contact
- **get_contact_chats**: List all chats involving a specific contact
- **get_last_interaction**: Get the most recent message with a contact
- **get_message_context**: Retrieve context around a specific message
- **send_message**: Send a WhatsApp message to a specified phone number or group JID
- **send_file**: Send a file (image, video, raw audio, document) to a specified recipient
- **send_audio_message**: Send an audio file as a WhatsApp voice message (requires the file to be an .ogg opus file or ffmpeg must be installed)
- **download_media**: Download media from a WhatsApp message and get the local file path

### Media Handling Features

The MCP server supports both sending and receiving various media types:

#### Media Sending

You can send various media types to your WhatsApp contacts:

- **Images, Videos, Documents**: Use the `send_file` tool to share any supported media type.
- **Voice Messages**: Use the `send_audio_message` tool to send audio files as playable WhatsApp voice messages.
  - For optimal compatibility, audio files should be in `.ogg` Opus format.
  - With FFmpeg installed, the system will automatically convert other audio formats (MP3, WAV, etc.) to the required format.
  - Without FFmpeg, you can still send raw audio files using the `send_file` tool, but they won't appear as playable voice messages.

#### Media Downloading

By default, just the metadata of the media is stored in the local database. The message will indicate that media was sent. To access this media you need to use the download_media tool which takes the `message_id` and `chat_jid` (which are shown when printing messages containing the meda), this downloads the media and then returns the file path which can be then opened or passed to another tool.

## Technical Details

1. Claude sends requests to the Python MCP server
2. The MCP server queries the Go bridge for WhatsApp data or directly to the SQLite database
3. The Go accesses the WhatsApp API and keeps the SQLite database up to date
4. Data flows back through the chain to Claude
5. When sending messages, the request flows from Claude through the MCP server to the Go bridge and to WhatsApp

## Troubleshooting

- If you encounter permission issues when running uv, you may need to add it to your PATH or use the full path to the executable.
- Make sure both the Go application and the Python server are running for the integration to work properly.

### WhatsApp Stops Syncing

The MCP server keeps answering from the local database even when the bridge is disconnected, so a dead bridge looks like a quiet WhatsApp. If the newest message across all chats is hours old, check the bridge log.

- **`Client outdated (405)`**: WhatsApp no longer accepts the bundled whatsmeow version. Update it and rebuild. Your session is kept, so no new QR scan is needed:

  ```bash
  cd whatsapp-bridge
  go get go.mau.fi/whatsmeow@latest && go mod tidy && go build -o whatsapp-bridge .
  ```

  Or download a newer release binary.
- **`Device logged out` / `401`**: WhatsApp removed the linked device. Restart the bridge and scan the new QR code (or `store/qr.png`) within a minute.

### Authentication Issues

- **QR Code Not Displaying**: If the QR code doesn't appear, try restarting the authentication script. If issues persist, check if your terminal supports displaying QR codes.
- **WhatsApp Already Logged In**: If your session is already active, the Go bridge will automatically reconnect without showing a QR code.
- **Device Limit Reached**: WhatsApp limits the number of linked devices. If you reach this limit, you'll need to remove an existing device from WhatsApp on your phone (Settings > Linked Devices).
- **No Messages Loading**: After initial authentication, it can take several minutes for your message history to load, especially if you have many chats.
- **WhatsApp Out of Sync**: If your WhatsApp messages get out of sync with the bridge, delete both database files (`whatsapp-bridge/store/messages.db` and `whatsapp-bridge/store/whatsapp.db`) and restart the bridge to re-authenticate.

For additional Claude Desktop integration troubleshooting, see the [MCP documentation](https://modelcontextprotocol.io/quickstart/server#claude-for-desktop-integration-issues). The documentation includes helpful tips for checking logs and resolving common issues.

## Contributing

Issues and pull requests are welcome. Open an issue for a bug or an idea, or send a PR.

- Run `go vet ./...` and `go test ./...` in `whatsapp-bridge/` before opening a PR. CI runs both on Linux, macOS and Windows.
- If you change `go.mod`, run `scripts/third-party-notices.sh` and commit the updated `THIRD_PARTY_NOTICES.md`.
- Keep the API locked down: new endpoints go behind the existing token check, and nothing should listen beyond 127.0.0.1.
- Never commit anything from `store/`. It holds your WhatsApp session, messages and API token.

## License

The source code in this repository is released under the MIT License (see [LICENSE](./LICENSE)). That covers the original code by Luke Harries and this fork's changes.

A compiled `whatsapp-bridge` binary also contains third-party Go modules, including [whatsmeow](https://github.com/tulir/whatsmeow) (MPL-2.0) and [go.mau.fi/libsignal](https://github.com/tulir/libsignal-protocol-go) (GPL-3.0). Because of libsignal, the binaries on the Releases page are distributed under the GNU GPL v3.0 ([LICENSES/GPL-3.0.txt](./LICENSES/GPL-3.0.txt)). Each release includes a `*-source-with-deps.tar.gz` archive with the exact source of every dependency, and [THIRD_PARTY_NOTICES.md](./THIRD_PARTY_NOTICES.md) reproduces each dependency's license. Regenerate the notices after changing `go.mod` with `scripts/third-party-notices.sh`.
