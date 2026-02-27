# gsheet-mcp-go

A lightweight local MCP server in Go for safe Google Spreadsheet operations.

Primary goals:
- Allow Codex to read sheet data (including full-sheet workflows)
- Prevent accidental overwrite of existing values with an explicit approval flow
- Keep auditable write history in JSONL logs

## Features

- Lightweight `stdio` MCP server
- Read tools: sheet listing, range read, full-sheet read
- Safe write flow:
  - Immediate commit when target cells are empty
  - Pending operation with `operation_id` when overwrite risk is detected
  - Re-validation at approval time; abort if data changed
- Audit logging:
  - `write_requires_approval`
  - `write_committed`
  - `write_committed_after_approval`
  - `write_rejected`
  - `write_aborted_stale`
  - `append_committed`

## Tools

- `gsheet_get_spreadsheet`
- `gsheet_list_sheets`
- `gsheet_read_values`
- `gsheet_read_all_sheets`
- `gsheet_safe_write_values`
- `gsheet_approve_pending_write`
- `gsheet_list_pending_writes`
- `gsheet_append_values`
- `gsheet_get_audit_logs`

## Setup

### 1. Google Cloud setup

1. Create a Google Cloud project.
2. Enable `Google Sheets API`.
3. Create a service account and generate a JSON key.
4. Share the target spreadsheet with the service account email.

Recommended hardening:
- Use protected ranges for critical cells.
- Keep permissions minimal.

### 2. Environment variables

The server automatically loads `.env` and `.env.local` from the project root at startup.
Existing process environment variables take precedence.

Set one of the following (required):
- `GOOGLE_APPLICATION_CREDENTIALS` (path to JSON key file)
- `GOOGLE_SERVICE_ACCOUNT_JSON` (raw JSON string)

Optional:
- `GOOGLE_IMPERSONATE_USER` (for domain-wide delegation in Google Workspace)
- `GSHEET_MCP_AUDIT_LOG_PATH` (default: `./logs/audit.jsonl`)
- `GSHEET_MCP_PENDING_TTL_SECONDS` (default: `900`)

Example:

```bash
cat > .env <<'EOF'
GOOGLE_APPLICATION_CREDENTIALS=/absolute/path/credentials.json
GSHEET_MCP_AUDIT_LOG_PATH=./logs/audit.jsonl
GSHEET_MCP_PENDING_TTL_SECONDS=900
EOF
```

### 3. Run

```bash
go mod tidy
go run ./cmd/gsheet-mcp-go
```

## Codex / MCP client config example

Set `command` to launch the server locally.

```json
{
  "mcpServers": {
    "gsheet-safe": {
      "command": "go",
      "args": ["run", "./cmd/gsheet-mcp-go"],
      "cwd": "/absolute/path/to/gsheet-mcp-go",
      "env": {
        "GOOGLE_APPLICATION_CREDENTIALS": "/absolute/path/to/credentials.json",
        "GSHEET_MCP_AUDIT_LOG_PATH": "/absolute/path/to/gsheet-mcp-go/logs/audit.jsonl",
        "GSHEET_MCP_PENDING_TTL_SECONDS": "900"
      }
    }
  }
}
```

## Safe write workflow

1. Call `gsheet_safe_write_values`.
2. If no existing values are in the target range, status is `written`.
3. If existing values are found, status is `requires_approval` with `operation_id`.
4. Review and call `gsheet_approve_pending_write` with `approve=true`.
5. If range contents changed after request creation, the operation returns `aborted_stale`.

To reject a pending operation:
- Call `gsheet_approve_pending_write` with `approve=false`.

## Audit logs

- Format: JSON Lines (`.jsonl`)
- Default path: `./logs/audit.jsonl`
- You can fetch recent entries via `gsheet_get_audit_logs`

## Development

```bash
go test ./...
```

## License

MIT
