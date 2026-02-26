# gsheet-mcp-go

Google Spreadsheet を安全に扱うための、ローカル実行向け MCP サーバー (`Go`) です。

主な目的:
- シート全体の読み取りを Codex から実行可能にする
- 既存値を上書きしそうな書き込みを自動ブロックし、承認フローを必須化する
- 書き込み操作を監査ログ(JSONL)に残す

## 特徴

- `stdio` で動作する軽量 MCP サーバー
- 読み取り系ツール: シート一覧、範囲読み取り、全シート読み取り
- 安全書き込み:
  - 空セルのみなら即時反映
  - 既存値がある場合は `operation_id` を発行して承認待ち
  - 承認時に再チェックして、値が変わっていたら中断
- 監査ログ:
  - `write_requires_approval`
  - `write_committed`
  - `write_committed_after_approval`
  - `write_rejected`
  - `write_aborted_stale`
  - `append_committed`

## 提供ツール

- `gsheet_get_spreadsheet`
- `gsheet_list_sheets`
- `gsheet_read_values`
- `gsheet_read_all_sheets`
- `gsheet_safe_write_values`
- `gsheet_approve_pending_write`
- `gsheet_list_pending_writes`
- `gsheet_append_values`
- `gsheet_get_audit_logs`

## セットアップ

### 1. Google Cloud 側

1. Google Cloud でプロジェクトを作成
2. `Google Sheets API` を有効化
3. サービスアカウントを作成し、JSON キーを発行
4. 対象 Spreadsheet をサービスアカウントのメールアドレスに共有

推奨:
- 可能なら対象シート側で Protected range を使って重要セルを保護
- 役割は最小権限にする

### 2. 環境変数

以下のどちらかを必須で設定:
- `GOOGLE_APPLICATION_CREDENTIALS` (JSONファイルパス)
- `GOOGLE_SERVICE_ACCOUNT_JSON` (JSON文字列)

任意:
- `GOOGLE_IMPERSONATE_USER` (Google Workspace の domain-wide delegation を使う場合)
- `GSHEET_MCP_AUDIT_LOG_PATH` (デフォルト: `./logs/audit.jsonl`)
- `GSHEET_MCP_PENDING_TTL_SECONDS` (デフォルト: `900` 秒)

例:

```bash
export GOOGLE_APPLICATION_CREDENTIALS="$PWD/credentials.json"
export GSHEET_MCP_AUDIT_LOG_PATH="$PWD/logs/audit.jsonl"
export GSHEET_MCP_PENDING_TTL_SECONDS=900
```

### 3. 実行

```bash
go mod tidy
go run ./cmd/gsheet-mcp-go
```

## Codex / MCP クライアント設定例

`command` はローカル実行コマンドを指定します。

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

## 安全書き込みフロー

1. `gsheet_safe_write_values` を呼ぶ
2. 既存値がない場合: 即時 `written`
3. 既存値がある場合: `requires_approval` + `operation_id`
4. 内容確認後、`gsheet_approve_pending_write` を `approve=true` で呼ぶ
5. 承認前と現在値が変わっていた場合は `aborted_stale` で中断

拒否する場合:
- `gsheet_approve_pending_write` に `approve=false`

## 監査ログ

- 形式: JSON Lines (`.jsonl`)
- デフォルトパス: `./logs/audit.jsonl`
- `gsheet_get_audit_logs` で最新エントリ確認可能

## 開発

```bash
go test ./...
```

## ライセンス

MIT
