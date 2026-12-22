# Changelog

Changes relative to the upstream project at commit `7d6a06d` (July 2025).

## v0.1.2 (2026-12-22)

### Security
- The bridge takes its port before anything else and stops if another program has it. It used to carry on without its API, and clients then gave that program the token and their messages.
- `store/api-token` is replaced at every start, so a token caught earlier stops working. **If your own client keeps the token in memory, read the file again for each request.** The bundled MCP server already does.
- Go 1.26.12, `golang.org/x/net` 0.65.0 and newer Python packages, which close known holes. `govulncheck` and `pip-audit` find none now. The MCP library stays on version 1, because version 2 renamed what this server uses.
- In the release workflow, only the upload step can write to the repository.

### Messages
- New `messages` column `forwarded`: 1 when somebody else wrote the message and it was passed on.
- A message that history sync brings a second time keeps its row, its quoted message and its sender device. It used to be replaced without them.
- Quoted messages are found in every kind of message. Locations, contacts, stickers and polls used to be missed.

### API
- Until WhatsApp is connected, a request with the right token gets `503`. Before, nothing was listening yet.

## v0.1.1 (2026-12-20)

- `WHATSAPP_BRIDGE_PORT` sets the API port (default 8080). An invalid value stops the bridge with an error.

## v0.1.0 (2026-12-20)

### Security
- The REST API binds to `127.0.0.1` instead of every interface (`:8080`). Before, anyone on the same network could send messages from the linked account.
- Every API request needs `Authorization: Bearer <token>`. The bridge creates a random 256-bit token in `store/api-token` (mode 0600) on first run. Comparison is constant-time.
- Requests carrying an `Origin` or `Sec-Fetch-Site` header are refused, so a web page open on the same machine can't reach the API.
- `store/` is created with mode 0700; `messages.db`, `whatsapp.db` and downloaded media are 0600.
- Message contents are no longer printed to stdout or the log; the default log level is WARN.

### Compatibility
- WhatsApp library updated to `v0.0.0-20261102152715-54038813c47f`, which fixes `Client outdated (405)` connection failures. Code updated for the new context-taking APIs.
- Go 1.26.

### Messages
- Text is extracted from WhatsApp Event cards (name, start, end, location, description), polls, edits and image, video and document captions. These were dropped before.
- Messages skipped for having no storable content are logged with their message kinds, unless they are an expected kind (reactions, protocol messages, poll votes and similar).
- History sync uses the same text extraction as live messages.
- New `messages` columns: `quoted_id`, `quoted_text` (first 200 characters of the quoted message) and `sender_device` (0 is the primary phone). Existing databases are migrated in place.

### Media
- Outgoing documents set `FileName` and a real MIME type. Phones showed them as "Untitled" before.
- Media downloads build the direct path with `url.RequestURI()`, keeping WhatsApp's signed query string.
- Downloaded files are named by a hash of the message ID, so attachments with the same timestamp file name no longer overwrite each other.

### New endpoints
- `POST /api/react`: react to a message. Restricted to the account's own chat (phone JID or LID) and to messages the account sent.
- `POST /api/backfill`: ask the phone for older messages in one chat (`chat_jid`, `count` up to 500). An on-demand backfill never moves a chat's last-message time backwards.
- `POST /api/checkonwhatsapp`, `/api/creategroup`, `/api/setgroupname`, `/api/setgroupphoto`, `/api/groupinfo`, `/api/updateparticipants`.

### Pairing
- The QR code is also written to `store/qr.png` while pairing is pending and removed once paired.

### MCP server
- Sends the bearer token on every bridge call, read from `store/api-token`.
- Finds the store through `WHATSAPP_STORE_DIR`, then the macOS service folder `~/Library/Application Support/WhatsAppMCPBridge/store`, then `../whatsapp-bridge/store`. `WHATSAPP_DB_PATH` still overrides the database file.
- Bridge address configurable with `WHATSAPP_API_URL`; the default is `http://127.0.0.1:8080/api`.

### Project
- Unit tests for the API guard, reactions, document messages, text extraction and media download paths.
- `THIRD_PARTY_NOTICES.md`, `LICENSES/` and `scripts/third-party-notices.sh` for binary distribution.
- GitHub Actions: tests on every push, and release binaries for macOS (arm64, amd64), Linux (amd64, arm64) and Windows (amd64).
