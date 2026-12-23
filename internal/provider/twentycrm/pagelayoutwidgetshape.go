package twentycrm

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// widgetGridPosition is the whole position of a widget in a grid tab.
type widgetGridPosition struct {
	LayoutMode string `json:"layoutMode"`
	Row        int    `json:"row"`
	Column     int    `json:"column"`
	RowSpan    int    `json:"rowSpan"`
	ColumnSpan int    `json:"columnSpan"`
}

func widgetTextClean(value string, max int, multiline bool) bool {
	if !utf8.ValidString(value) || strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > max {
		return false
	}
	for _, r := range value {
		if multiline && (r == '\n' || r == '\t') {
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// widgetTitle checks a title and returns it the way Twenty stores it: trimmed, with runs of white space
// collapsed, so that the answer can be compared with it.
func widgetTitle(title string) (string, bool) {
	if !widgetTextClean(title, dashboardWidgetTitleMax, false) {
		return "", false
	}
	return strings.Join(strings.Fields(title), " "), true
}

// widgetPositionArgs is the position argument; every member must be present.
type widgetPositionArgs struct {
	Row        *float64 `json:"row"`
	Column     *float64 `json:"column"`
	RowSpan    *float64 `json:"row_span"`
	ColumnSpan *float64 `json:"column_span"`
}

func wholeNumber(value *float64, min, max int) (int, bool) {
	if value == nil || *value < float64(min) || *value > float64(max) || *value != float64(int(*value)) {
		return 0, false
	}
	return int(*value), true
}

// gridPosition checks the grid rules of Twenty: columns 0 through 11 inside 12 columns, rows inside 100.
func gridPosition(args *widgetPositionArgs) (*widgetGridPosition, bool) {
	if args == nil {
		return nil, false
	}
	row, rowOK := wholeNumber(args.Row, 0, widgetGridRows-1)
	column, columnOK := wholeNumber(args.Column, 0, widgetGridColumns-1)
	rowSpan, rowSpanOK := wholeNumber(args.RowSpan, 1, widgetGridRows)
	columnSpan, columnSpanOK := wholeNumber(args.ColumnSpan, 1, widgetGridColumns)
	if !rowOK || !columnOK || !rowSpanOK || !columnSpanOK || column+columnSpan > widgetGridColumns ||
		row+rowSpan > widgetGridRows {
		return nil, false
	}
	return &widgetGridPosition{LayoutMode: "GRID", Row: row, Column: column, RowSpan: rowSpan, ColumnSpan: columnSpan}, true
}

func samePosition(raw json.RawMessage, want *widgetGridPosition) bool {
	var got struct {
		LayoutMode string   `json:"layoutMode"`
		Row        *float64 `json:"row"`
		Column     *float64 `json:"column"`
		RowSpan    *float64 `json:"rowSpan"`
		ColumnSpan *float64 `json:"columnSpan"`
	}
	if json.Unmarshal(raw, &got) != nil || got.LayoutMode != want.LayoutMode {
		return false
	}
	return got.Row != nil && *got.Row == float64(want.Row) && got.Column != nil && *got.Column == float64(want.Column) &&
		got.RowSpan != nil && *got.RowSpan == float64(want.RowSpan) &&
		got.ColumnSpan != nil && *got.ColumnSpan == float64(want.ColumnSpan)
}

func projectWidgetPosition(raw json.RawMessage) *WidgetPosition {
	var position struct {
		LayoutMode string   `json:"layoutMode"`
		Row        *float64 `json:"row"`
		Column     *float64 `json:"column"`
		RowSpan    *float64 `json:"rowSpan"`
		ColumnSpan *float64 `json:"columnSpan"`
		Index      *float64 `json:"index"`
	}
	if isNull(raw) || json.Unmarshal(raw, &position) != nil {
		return nil
	}
	return &WidgetPosition{LayoutMode: enumToken(tabLayoutModes, position.LayoutMode),
		Row: optionalNumber(position.Row), Column: optionalNumber(position.Column),
		RowSpan: optionalNumber(position.RowSpan), ColumnSpan: optionalNumber(position.ColumnSpan),
		Index: optionalNumber(position.Index)}
}

// parseWidgetAnswer checks that the answer names the requested widget in the requested tab, and reports it.
