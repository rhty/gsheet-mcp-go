package sheets

import (
	"context"
	"fmt"
	"os"

	"github.com/rhty/gsheet-mcp-go/internal/config"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/option"
	gsheets "google.golang.org/api/sheets/v4"
)

// Client is a thin wrapper around the Google Sheets API service.
type Client struct {
	svc *gsheets.Service
}

func NewClient(ctx context.Context, cfg config.Config) (*Client, error) {
	credJSON, opts, err := credentialOptions(cfg)
	if err != nil {
		return nil, err
	}

	if cfg.ImpersonateUser != "" {
		jwtCfg, err := google.JWTConfigFromJSON(credJSON, gsheets.SpreadsheetsScope)
		if err != nil {
			return nil, fmt.Errorf("parse service account json for impersonation: %w", err)
		}
		jwtCfg.Subject = cfg.ImpersonateUser
		opts = []option.ClientOption{option.WithHTTPClient(jwtCfg.Client(ctx))}
	}

	svc, err := gsheets.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("create sheets service: %w", err)
	}

	return &Client{svc: svc}, nil
}

func (c *Client) GetSpreadsheet(ctx context.Context, spreadsheetID string, includeGridData bool) (*gsheets.Spreadsheet, error) {
	res, err := c.svc.Spreadsheets.Get(spreadsheetID).IncludeGridData(includeGridData).Context(ctx).Do()
	if err != nil {
		return nil, fmt.Errorf("get spreadsheet: %w", err)
	}
	return res, nil
}

func (c *Client) ReadValues(ctx context.Context, spreadsheetID, readRange, majorDimension, valueRenderOption, dateTimeRenderOption string) (*gsheets.ValueRange, error) {
	call := c.svc.Spreadsheets.Values.Get(spreadsheetID, readRange).Context(ctx)
	if majorDimension != "" {
		call = call.MajorDimension(majorDimension)
	}
	if valueRenderOption != "" {
		call = call.ValueRenderOption(valueRenderOption)
	}
	if dateTimeRenderOption != "" {
		call = call.DateTimeRenderOption(dateTimeRenderOption)
	}

	res, err := call.Do()
	if err != nil {
		return nil, fmt.Errorf("read values: %w", err)
	}
	return res, nil
}

func (c *Client) UpdateValues(ctx context.Context, spreadsheetID, writeRange string, values [][]any, valueInputOption string) (*gsheets.UpdateValuesResponse, error) {
	body := &gsheets.ValueRange{Values: values}
	res, err := c.svc.Spreadsheets.Values.Update(spreadsheetID, writeRange, body).
		ValueInputOption(valueInputOption).
		Context(ctx).
		Do()
	if err != nil {
		return nil, fmt.Errorf("update values: %w", err)
	}
	return res, nil
}

func (c *Client) AppendValues(ctx context.Context, spreadsheetID, writeRange string, values [][]any, valueInputOption, insertDataOption string) (*gsheets.AppendValuesResponse, error) {
	body := &gsheets.ValueRange{Values: values}
	call := c.svc.Spreadsheets.Values.Append(spreadsheetID, writeRange, body).
		ValueInputOption(valueInputOption).
		Context(ctx)
	if insertDataOption != "" {
		call = call.InsertDataOption(insertDataOption)
	}

	res, err := call.Do()
	if err != nil {
		return nil, fmt.Errorf("append values: %w", err)
	}
	return res, nil
}

func (c *Client) ListSheets(ctx context.Context, spreadsheetID string) ([]map[string]any, error) {
	meta, err := c.svc.Spreadsheets.Get(spreadsheetID).Fields("sheets(properties(sheetId,title,index,gridProperties(rowCount,columnCount)))").Context(ctx).Do()
	if err != nil {
		return nil, fmt.Errorf("list sheets: %w", err)
	}

	out := make([]map[string]any, 0, len(meta.Sheets))
	for _, sh := range meta.Sheets {
		if sh.Properties == nil {
			continue
		}
		out = append(out, map[string]any{
			"sheet_id":     sh.Properties.SheetId,
			"title":        sh.Properties.Title,
			"index":        sh.Properties.Index,
			"row_count":    sh.Properties.GridProperties.RowCount,
			"column_count": sh.Properties.GridProperties.ColumnCount,
		})
	}
	return out, nil
}

func credentialOptions(cfg config.Config) ([]byte, []option.ClientOption, error) {
	if cfg.CredentialsJSON != "" {
		return []byte(cfg.CredentialsJSON), []option.ClientOption{
			option.WithCredentialsJSON([]byte(cfg.CredentialsJSON)),
			option.WithScopes(gsheets.SpreadsheetsScope),
		}, nil
	}

	b, err := os.ReadFile(cfg.CredentialsFile)
	if err != nil {
		return nil, nil, fmt.Errorf("read credentials file: %w", err)
	}

	return b, []option.ClientOption{
		option.WithCredentialsFile(cfg.CredentialsFile),
		option.WithScopes(gsheets.SpreadsheetsScope),
	}, nil
}
