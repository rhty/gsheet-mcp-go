package mcpserver

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/rhty/gsheet-mcp-go/internal/audit"
	"github.com/rhty/gsheet-mcp-go/internal/safewrite"
	sheetclient "github.com/rhty/gsheet-mcp-go/internal/sheets"
)

const (
	defaultValueInputOption = "USER_ENTERED"
)

type App struct {
	sheets  *sheetclient.Client
	audit   *audit.Logger
	pending *safewrite.Manager
}

func New(sheets *sheetclient.Client, auditLogger *audit.Logger, pending *safewrite.Manager) *server.MCPServer {
	app := &App{sheets: sheets, audit: auditLogger, pending: pending}

	s := server.NewMCPServer(
		"gsheet-safe-mcp",
		"0.1.0",
		server.WithToolCapabilities(true),
		server.WithRecovery(),
		server.WithInstructions("An MCP server for safe Google Spreadsheet read/write operations. Writes that may overwrite existing values require an explicit approval step."),
	)

	app.registerTools(s)
	return s
}

func (a *App) registerTools(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("gsheet_get_spreadsheet",
		mcp.WithDescription("Get spreadsheet metadata"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithString("spreadsheet_id", mcp.Required(), mcp.Description("Google Spreadsheet ID")),
		mcp.WithBoolean("include_grid_data", mcp.Description("If true, include grid data (larger response)")),
	), a.handleGetSpreadsheet)

	s.AddTool(mcp.NewTool("gsheet_list_sheets",
		mcp.WithDescription("List sheets in a spreadsheet"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithString("spreadsheet_id", mcp.Required(), mcp.Description("Google Spreadsheet ID")),
	), a.handleListSheets)

	s.AddTool(mcp.NewTool("gsheet_read_values",
		mcp.WithDescription("Read values from an arbitrary range"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithString("spreadsheet_id", mcp.Required(), mcp.Description("Google Spreadsheet ID")),
		mcp.WithString("range", mcp.Required(), mcp.Description("A1 notation range (e.g. Sheet1!A1:D10)")),
		mcp.WithString("major_dimension", mcp.Description("ROWS or COLUMNS")),
		mcp.WithString("value_render_option", mcp.Description("FORMATTED_VALUE, UNFORMATTED_VALUE, FORMULA")),
		mcp.WithString("date_time_render_option", mcp.Description("SERIAL_NUMBER or FORMATTED_STRING")),
	), a.handleReadValues)

	s.AddTool(mcp.NewTool("gsheet_read_all_sheets",
		mcp.WithDescription("Read used cells from all sheets in a spreadsheet"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithString("spreadsheet_id", mcp.Required(), mcp.Description("Google Spreadsheet ID")),
		mcp.WithBoolean("include_empty_sheets", mcp.Description("Include empty sheets in output")),
		mcp.WithNumber("max_sheets", mcp.Description("Maximum number of sheets to read. 0 means unlimited"), mcp.Min(0)),
		mcp.WithString("major_dimension", mcp.Description("ROWS or COLUMNS")),
		mcp.WithString("value_render_option", mcp.Description("FORMATTED_VALUE, UNFORMATTED_VALUE, FORMULA")),
		mcp.WithString("date_time_render_option", mcp.Description("SERIAL_NUMBER or FORMATTED_STRING")),
	), a.handleReadAllSheets)

	s.AddTool(mcp.NewTool("gsheet_safe_write_values",
		mcp.WithDescription("Write values safely. If target cells already contain values, create a pending operation for approval"),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithString("spreadsheet_id", mcp.Required(), mcp.Description("Google Spreadsheet ID")),
		mcp.WithString("range", mcp.Required(), mcp.Description("A1 notation range (e.g. Sheet1!B2:D5)")),
		mcp.WithArray("values", mcp.Required(), mcp.Description("2D array of values to write"), mcp.Items(map[string]any{"type": "array"})),
		mcp.WithString("value_input_option", mcp.Description("RAW or USER_ENTERED (default: USER_ENTERED)")),
		mcp.WithString("requester_note", mcp.Description("Optional note stored in audit logs")),
	), a.handleSafeWriteValues)

	s.AddTool(mcp.NewTool("gsheet_approve_pending_write",
		mcp.WithDescription("Approve or reject a pending overwrite operation"),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithString("operation_id", mcp.Required(), mcp.Description("operation_id returned by gsheet_safe_write_values")),
		mcp.WithBoolean("approve", mcp.Required(), mcp.Description("true: approve and execute / false: reject")),
	), a.handleApprovePendingWrite)

	s.AddTool(mcp.NewTool("gsheet_list_pending_writes",
		mcp.WithDescription("List pending overwrite operations"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(false),
	), a.handleListPendingWrites)

	s.AddTool(mcp.NewTool("gsheet_append_values",
		mcp.WithDescription("Append values safely by adding rows (helps avoid overwriting existing cells)"),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithString("spreadsheet_id", mcp.Required(), mcp.Description("Google Spreadsheet ID")),
		mcp.WithString("range", mcp.Required(), mcp.Description("A1 notation range (e.g. Sheet1!A:D)")),
		mcp.WithArray("values", mcp.Required(), mcp.Description("2D array of values to append"), mcp.Items(map[string]any{"type": "array"})),
		mcp.WithString("value_input_option", mcp.Description("RAW or USER_ENTERED (default: USER_ENTERED)")),
		mcp.WithString("insert_data_option", mcp.Description("INSERT_ROWS or OVERWRITE (default: INSERT_ROWS)")),
		mcp.WithString("requester_note", mcp.Description("Optional note stored in audit logs")),
	), a.handleAppendValues)

	s.AddTool(mcp.NewTool("gsheet_get_audit_logs",
		mcp.WithDescription("Read latest entries from the audit log (JSONL)"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithNumber("limit", mcp.Description("Number of entries to return. Default: 50"), mcp.Min(1), mcp.Max(1000)),
	), a.handleGetAuditLogs)
}

type getSpreadsheetArgs struct {
	SpreadsheetID   string `json:"spreadsheet_id"`
	IncludeGridData bool   `json:"include_grid_data"`
}

func (a *App) handleGetSpreadsheet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args getSpreadsheetArgs
	if err := req.BindArguments(&args); err != nil {
		return mcp.NewToolResultErrorFromErr("invalid arguments", err), nil
	}
	if strings.TrimSpace(args.SpreadsheetID) == "" {
		return mcp.NewToolResultError("spreadsheet_id is required"), nil
	}

	res, err := a.sheets.GetSpreadsheet(ctx, args.SpreadsheetID, args.IncludeGridData)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("failed to get spreadsheet", err), nil
	}
	return mcp.NewToolResultStructured(res, fmt.Sprintf("spreadsheet: %s", res.SpreadsheetId)), nil
}

type listSheetsArgs struct {
	SpreadsheetID string `json:"spreadsheet_id"`
}

func (a *App) handleListSheets(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args listSheetsArgs
	if err := req.BindArguments(&args); err != nil {
		return mcp.NewToolResultErrorFromErr("invalid arguments", err), nil
	}
	if strings.TrimSpace(args.SpreadsheetID) == "" {
		return mcp.NewToolResultError("spreadsheet_id is required"), nil
	}

	res, err := a.sheets.ListSheets(ctx, args.SpreadsheetID)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("failed to list sheets", err), nil
	}
	return mcp.NewToolResultStructured(map[string]any{"sheets": res}, fmt.Sprintf("sheets: %d", len(res))), nil
}

type readValuesArgs struct {
	SpreadsheetID        string `json:"spreadsheet_id"`
	Range                string `json:"range"`
	MajorDimension       string `json:"major_dimension"`
	ValueRenderOption    string `json:"value_render_option"`
	DateTimeRenderOption string `json:"date_time_render_option"`
}

func (a *App) handleReadValues(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args readValuesArgs
	if err := req.BindArguments(&args); err != nil {
		return mcp.NewToolResultErrorFromErr("invalid arguments", err), nil
	}
	if strings.TrimSpace(args.SpreadsheetID) == "" || strings.TrimSpace(args.Range) == "" {
		return mcp.NewToolResultError("spreadsheet_id and range are required"), nil
	}

	res, err := a.sheets.ReadValues(ctx, args.SpreadsheetID, args.Range, args.MajorDimension, args.ValueRenderOption, args.DateTimeRenderOption)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("failed to read values", err), nil
	}
	return mcp.NewToolResultStructured(res, fmt.Sprintf("read range: %s", res.Range)), nil
}

type readAllSheetsArgs struct {
	SpreadsheetID        string  `json:"spreadsheet_id"`
	IncludeEmptySheets   bool    `json:"include_empty_sheets"`
	MaxSheets            float64 `json:"max_sheets"`
	MajorDimension       string  `json:"major_dimension"`
	ValueRenderOption    string  `json:"value_render_option"`
	DateTimeRenderOption string  `json:"date_time_render_option"`
}

func (a *App) handleReadAllSheets(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args readAllSheetsArgs
	if err := req.BindArguments(&args); err != nil {
		return mcp.NewToolResultErrorFromErr("invalid arguments", err), nil
	}
	if strings.TrimSpace(args.SpreadsheetID) == "" {
		return mcp.NewToolResultError("spreadsheet_id is required"), nil
	}

	sheetMeta, err := a.sheets.ListSheets(ctx, args.SpreadsheetID)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("failed to list sheets", err), nil
	}

	maxSheets := int(args.MaxSheets)
	out := make([]map[string]any, 0, len(sheetMeta))
	for i, sh := range sheetMeta {
		if maxSheets > 0 && i >= maxSheets {
			break
		}

		title, _ := sh["title"].(string)
		if strings.TrimSpace(title) == "" {
			continue
		}

		res, err := a.sheets.ReadValues(ctx, args.SpreadsheetID, title, args.MajorDimension, args.ValueRenderOption, args.DateTimeRenderOption)
		if err != nil {
			out = append(out, map[string]any{
				"title": title,
				"error": err.Error(),
			})
			continue
		}

		if len(res.Values) == 0 && !args.IncludeEmptySheets {
			continue
		}

		out = append(out, map[string]any{
			"title":  title,
			"range":  res.Range,
			"values": res.Values,
		})
	}

	return mcp.NewToolResultStructured(map[string]any{
		"spreadsheet_id": args.SpreadsheetID,
		"sheet_count":    len(out),
		"sheets":         out,
	}, fmt.Sprintf("read all sheets: %d", len(out))), nil
}

type safeWriteValuesArgs struct {
	SpreadsheetID    string  `json:"spreadsheet_id"`
	Range            string  `json:"range"`
	Values           [][]any `json:"values"`
	ValueInputOption string  `json:"value_input_option"`
	RequesterNote    string  `json:"requester_note"`
}

func (a *App) handleSafeWriteValues(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args safeWriteValuesArgs
	if err := req.BindArguments(&args); err != nil {
		return mcp.NewToolResultErrorFromErr("invalid arguments", err), nil
	}
	if err := validateWriteArgs(args.SpreadsheetID, args.Range, args.Values); err != nil {
		return mcp.NewToolResultErrorFromErr("invalid write request", err), nil
	}

	valueInputOption := strings.TrimSpace(args.ValueInputOption)
	if valueInputOption == "" {
		valueInputOption = defaultValueInputOption
	}

	current, err := a.sheets.ReadValues(ctx, args.SpreadsheetID, args.Range, "ROWS", "UNFORMATTED_VALUE", "SERIAL_NUMBER")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("failed to read current range before write", err), nil
	}

	conflicts := safewrite.CountNonEmpty(current.Values)
	if conflicts > 0 {
		op, err := a.pending.Create(safewrite.PendingWrite{
			SpreadsheetID:    args.SpreadsheetID,
			Range:            args.Range,
			Values:           args.Values,
			BeforeValues:     current.Values,
			ValueInputOption: valueInputOption,
			RequesterNote:    args.RequesterNote,
			ConflictCells:    conflicts,
		})
		if err != nil {
			return mcp.NewToolResultErrorFromErr("failed to create pending write", err), nil
		}

		if err := a.audit.Log(audit.Entry{
			Action:        "write_requires_approval",
			SpreadsheetID: args.SpreadsheetID,
			Range:         args.Range,
			OperationID:   op.ID,
			Status:        "PENDING_APPROVAL",
			RequesterNote: args.RequesterNote,
			ConflictCells: conflicts,
			BeforeValues:  current.Values,
			AfterValues:   args.Values,
		}); err != nil {
			log.Printf("audit log error: %v", err)
		}

		return mcp.NewToolResultStructured(map[string]any{
			"status":           "requires_approval",
			"operation_id":     op.ID,
			"expires_at":       op.ExpiresAt,
			"conflict_cells":   conflicts,
			"before_values":    current.Values,
			"requested_values": args.Values,
			"message":          "target range already has values. call gsheet_approve_pending_write to approve/deny.",
		}, "write blocked: approval required"), nil
	}

	res, err := a.sheets.UpdateValues(ctx, args.SpreadsheetID, args.Range, args.Values, valueInputOption)
	if err != nil {
		if logErr := a.audit.Log(audit.Entry{
			Action:        "write_failed",
			SpreadsheetID: args.SpreadsheetID,
			Range:         args.Range,
			Status:        "FAILED",
			RequesterNote: args.RequesterNote,
			AfterValues:   args.Values,
			Error:         err.Error(),
		}); logErr != nil {
			log.Printf("audit log error: %v", logErr)
		}
		return mcp.NewToolResultErrorFromErr("failed to write values", err), nil
	}

	if err := a.audit.Log(audit.Entry{
		Action:        "write_committed",
		SpreadsheetID: args.SpreadsheetID,
		Range:         args.Range,
		Status:        "COMMITTED",
		RequesterNote: args.RequesterNote,
		AfterValues:   args.Values,
		UpdatedRange:  res.UpdatedRange,
		Metadata: map[string]any{
			"updated_rows":    res.UpdatedRows,
			"updated_columns": res.UpdatedColumns,
			"updated_cells":   res.UpdatedCells,
		},
	}); err != nil {
		log.Printf("audit log error: %v", err)
	}

	return mcp.NewToolResultStructured(map[string]any{
		"status":          "written",
		"updated_range":   res.UpdatedRange,
		"updated_rows":    res.UpdatedRows,
		"updated_columns": res.UpdatedColumns,
		"updated_cells":   res.UpdatedCells,
	}, "write committed"), nil
}

type approvePendingWriteArgs struct {
	OperationID string `json:"operation_id"`
	Approve     bool   `json:"approve"`
}

func (a *App) handleApprovePendingWrite(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args approvePendingWriteArgs
	if err := req.BindArguments(&args); err != nil {
		return mcp.NewToolResultErrorFromErr("invalid arguments", err), nil
	}
	args.OperationID = strings.TrimSpace(args.OperationID)
	if args.OperationID == "" {
		return mcp.NewToolResultError("operation_id is required"), nil
	}

	op, ok := a.pending.Get(args.OperationID)
	if !ok {
		return mcp.NewToolResultError("pending operation not found or expired"), nil
	}

	if !args.Approve {
		a.pending.Delete(op.ID)
		if err := a.audit.Log(audit.Entry{
			Action:        "write_rejected",
			SpreadsheetID: op.SpreadsheetID,
			Range:         op.Range,
			OperationID:   op.ID,
			Status:        "REJECTED",
			RequesterNote: op.RequesterNote,
			BeforeValues:  op.BeforeValues,
			AfterValues:   op.Values,
			ConflictCells: op.ConflictCells,
		}); err != nil {
			log.Printf("audit log error: %v", err)
		}

		return mcp.NewToolResultStructured(map[string]any{
			"status":       "rejected",
			"operation_id": op.ID,
		}, "pending write rejected"), nil
	}

	current, err := a.sheets.ReadValues(ctx, op.SpreadsheetID, op.Range, "ROWS", "UNFORMATTED_VALUE", "SERIAL_NUMBER")
	if err != nil {
		return mcp.NewToolResultErrorFromErr("failed to read current range", err), nil
	}
	if !safewrite.ValuesEqual(current.Values, op.BeforeValues) {
		a.pending.Delete(op.ID)
		if err := a.audit.Log(audit.Entry{
			Action:        "write_aborted_stale",
			SpreadsheetID: op.SpreadsheetID,
			Range:         op.Range,
			OperationID:   op.ID,
			Status:        "ABORTED_STALE",
			RequesterNote: op.RequesterNote,
			BeforeValues:  op.BeforeValues,
			AfterValues:   op.Values,
			Metadata: map[string]any{
				"current_values": current.Values,
			},
		}); err != nil {
			log.Printf("audit log error: %v", err)
		}

		return mcp.NewToolResultStructured(map[string]any{
			"status":         "aborted_stale",
			"operation_id":   op.ID,
			"current_values": current.Values,
			"message":        "range changed since approval request. rerun gsheet_safe_write_values.",
		}, "pending write aborted because data changed"), nil
	}

	res, err := a.sheets.UpdateValues(ctx, op.SpreadsheetID, op.Range, op.Values, op.ValueInputOption)
	if err != nil {
		if logErr := a.audit.Log(audit.Entry{
			Action:        "write_failed_after_approval",
			SpreadsheetID: op.SpreadsheetID,
			Range:         op.Range,
			OperationID:   op.ID,
			Status:        "FAILED",
			RequesterNote: op.RequesterNote,
			BeforeValues:  op.BeforeValues,
			AfterValues:   op.Values,
			Error:         err.Error(),
		}); logErr != nil {
			log.Printf("audit log error: %v", logErr)
		}
		return mcp.NewToolResultErrorFromErr("failed to execute approved write", err), nil
	}

	a.pending.Delete(op.ID)
	if err := a.audit.Log(audit.Entry{
		Action:        "write_committed_after_approval",
		SpreadsheetID: op.SpreadsheetID,
		Range:         op.Range,
		OperationID:   op.ID,
		Status:        "COMMITTED",
		RequesterNote: op.RequesterNote,
		BeforeValues:  op.BeforeValues,
		AfterValues:   op.Values,
		UpdatedRange:  res.UpdatedRange,
		Metadata: map[string]any{
			"updated_rows":    res.UpdatedRows,
			"updated_columns": res.UpdatedColumns,
			"updated_cells":   res.UpdatedCells,
		},
	}); err != nil {
		log.Printf("audit log error: %v", err)
	}

	return mcp.NewToolResultStructured(map[string]any{
		"status":          "written",
		"operation_id":    op.ID,
		"updated_range":   res.UpdatedRange,
		"updated_rows":    res.UpdatedRows,
		"updated_columns": res.UpdatedColumns,
		"updated_cells":   res.UpdatedCells,
	}, "approved write committed"), nil
}

func (a *App) handleListPendingWrites(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	ops := a.pending.List()
	return mcp.NewToolResultStructured(map[string]any{
		"count":   len(ops),
		"pending": ops,
	}, fmt.Sprintf("pending writes: %d", len(ops))), nil
}

type appendValuesArgs struct {
	SpreadsheetID    string  `json:"spreadsheet_id"`
	Range            string  `json:"range"`
	Values           [][]any `json:"values"`
	ValueInputOption string  `json:"value_input_option"`
	InsertDataOption string  `json:"insert_data_option"`
	RequesterNote    string  `json:"requester_note"`
}

func (a *App) handleAppendValues(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args appendValuesArgs
	if err := req.BindArguments(&args); err != nil {
		return mcp.NewToolResultErrorFromErr("invalid arguments", err), nil
	}
	if err := validateWriteArgs(args.SpreadsheetID, args.Range, args.Values); err != nil {
		return mcp.NewToolResultErrorFromErr("invalid append request", err), nil
	}

	valueInputOption := strings.TrimSpace(args.ValueInputOption)
	if valueInputOption == "" {
		valueInputOption = defaultValueInputOption
	}

	insertDataOption := strings.TrimSpace(args.InsertDataOption)
	if insertDataOption == "" {
		insertDataOption = "INSERT_ROWS"
	}

	res, err := a.sheets.AppendValues(ctx, args.SpreadsheetID, args.Range, args.Values, valueInputOption, insertDataOption)
	if err != nil {
		if logErr := a.audit.Log(audit.Entry{
			Action:        "append_failed",
			SpreadsheetID: args.SpreadsheetID,
			Range:         args.Range,
			Status:        "FAILED",
			RequesterNote: args.RequesterNote,
			AfterValues:   args.Values,
			Error:         err.Error(),
		}); logErr != nil {
			log.Printf("audit log error: %v", logErr)
		}
		return mcp.NewToolResultErrorFromErr("failed to append values", err), nil
	}

	if err := a.audit.Log(audit.Entry{
		Action:        "append_committed",
		SpreadsheetID: args.SpreadsheetID,
		Range:         args.Range,
		Status:        "COMMITTED",
		RequesterNote: args.RequesterNote,
		AfterValues:   args.Values,
		UpdatedRange:  res.Updates.UpdatedRange,
		Metadata: map[string]any{
			"updated_rows":    res.Updates.UpdatedRows,
			"updated_columns": res.Updates.UpdatedColumns,
			"updated_cells":   res.Updates.UpdatedCells,
			"table_range":     res.TableRange,
		},
	}); err != nil {
		log.Printf("audit log error: %v", err)
	}

	return mcp.NewToolResultStructured(map[string]any{
		"status":          "appended",
		"table_range":     res.TableRange,
		"updated_range":   res.Updates.UpdatedRange,
		"updated_rows":    res.Updates.UpdatedRows,
		"updated_columns": res.Updates.UpdatedColumns,
		"updated_cells":   res.Updates.UpdatedCells,
	}, "append committed"), nil
}

type getAuditLogsArgs struct {
	Limit float64 `json:"limit"`
}

func (a *App) handleGetAuditLogs(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args getAuditLogsArgs
	if err := req.BindArguments(&args); err != nil {
		return mcp.NewToolResultErrorFromErr("invalid arguments", err), nil
	}

	limit := int(args.Limit)
	if limit <= 0 {
		limit = 50
	}

	entries, err := a.audit.ReadRecent(limit)
	if err != nil {
		return mcp.NewToolResultErrorFromErr("failed to read audit logs", err), nil
	}

	return mcp.NewToolResultStructured(map[string]any{
		"log_path": a.audit.Path(),
		"count":    len(entries),
		"entries":  entries,
	}, fmt.Sprintf("audit logs: %d", len(entries))), nil
}

func validateWriteArgs(spreadsheetID, writeRange string, values [][]any) error {
	if strings.TrimSpace(spreadsheetID) == "" {
		return fmt.Errorf("spreadsheet_id is required")
	}
	if strings.TrimSpace(writeRange) == "" {
		return fmt.Errorf("range is required")
	}
	if len(values) == 0 {
		return fmt.Errorf("values must not be empty")
	}
	for i := range values {
		if len(values[i]) == 0 {
			return fmt.Errorf("values[%d] must not be empty", i)
		}
	}
	return nil
}
