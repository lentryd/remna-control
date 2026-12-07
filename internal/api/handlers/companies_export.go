package handlers

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/xuri/excelize/v2"

	"remna-control/ent"
	"remna-control/internal/money"
)

type statementTexts struct {
	summarySheet, segmentSheet, total string
	summary, segments                 []any
}

var statementTextsByLang = map[string]statementTexts{
	"ru": {
		summarySheet: "Сотрудники", segmentSheet: "Отрезки", total: "Итого",
		summary:  []any{"Пользователь", "Метка", "Дней", "Сумма"},
		segments: []any{"Пользователь", "Метка", "Тариф", "С", "По", "Дней", "Дней в периоде", "Цена в месяц", "Сумма"},
	},
	"en": {
		summarySheet: "Employees", segmentSheet: "Segments", total: "Total",
		summary:  []any{"User", "Label", "Days", "Amount"},
		segments: []any{"User", "Label", "Tariff", "From", "To", "Days", "Days in period", "Monthly price", "Amount"},
	},
}

// ExportCompanyStatement downloads one statement as an xlsx workbook.
func (h *Handlers) ExportCompanyStatement(c *fiber.Ctx) error {
	st, lines, labels, err := h.statementData(c)
	if err != nil {
		return err
	}
	loc := h.Company.Location()
	buf, err := statementXLSX(st, lines, labels, c.Query("lang"), loc)
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="statement-%d-%s.xlsx"`, st.CompanyID, st.PeriodFrom.In(loc).Format(time.DateOnly)))
	return c.Send(buf.Bytes())
}

// statementXLSX renders a statement as two sheets: totals per employee, and
// every segment. lines come ordered by employee.
func statementXLSX(st *ent.CompanyStatement, lines []*ent.StatementLine, labels map[int]string, lang string, loc *time.Location) (*bytes.Buffer, error) {
	tx, ok := statementTextsByLang[strings.ToLower(lang)]
	if !ok {
		tx = statementTextsByLang["ru"]
	}

	type employee struct {
		username, label string
		days            int
		amount          int64
	}
	var employees []*employee
	byKey := map[string]*employee{}
	label := func(l *ent.StatementLine) string {
		if l.MemberID == nil {
			return ""
		}
		return labels[*l.MemberID]
	}
	for _, l := range lines {
		key := "u:" + l.Username
		if l.MemberID != nil {
			key = fmt.Sprint("m:", *l.MemberID)
		}
		e := byKey[key]
		if e == nil {
			e = &employee{username: l.Username, label: label(l)}
			byKey[key] = e
			employees = append(employees, e)
		}
		e.days += l.Days
		e.amount += l.Amount
	}

	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", tx.summarySheet); err != nil {
		return nil, err
	}
	if _, err := f.NewSheet(tx.segmentSheet); err != nil {
		return nil, err
	}
	bold, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, err
	}
	moneyFmt, dateFmt := "#,##0.00", "dd.mm.yyyy"
	moneyStyle, err := f.NewStyle(&excelize.Style{CustomNumFmt: &moneyFmt})
	if err != nil {
		return nil, err
	}
	dateStyle, err := f.NewStyle(&excelize.Style{CustomNumFmt: &dateFmt})
	if err != nil {
		return nil, err
	}
	// Excel dates have no zone: keep the calendar day of loc
	day := func(t time.Time) excelize.Cell {
		y, m, d := t.In(loc).Date()
		return excelize.Cell{StyleID: dateStyle, Value: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
	}
	sum := func(v int64) excelize.Cell { return excelize.Cell{StyleID: moneyStyle, Value: money.ToMajor(v)} }

	sheet := func(name string, widths []float64, header []any, rows [][]any) error {
		w, err := f.NewStreamWriter(name)
		if err != nil {
			return err
		}
		for i, width := range widths {
			if err := w.SetColWidth(i+1, i+1, width); err != nil {
				return err
			}
		}
		if err := w.SetRow("A1", header, excelize.RowOpts{StyleID: bold}); err != nil {
			return err
		}
		for i, row := range rows {
			if err := w.SetRow(fmt.Sprintf("A%d", i+2), row); err != nil {
				return err
			}
		}
		return w.Flush()
	}

	summary := make([][]any, 0, len(employees)+1)
	for _, e := range employees {
		summary = append(summary, []any{e.username, e.label, e.days, sum(e.amount)})
	}
	summary = append(summary, []any{tx.total, nil, nil, sum(st.Total)})
	if err := sheet(tx.summarySheet, []float64{24, 48, 10, 14}, tx.summary, summary); err != nil {
		return nil, err
	}

	segments := make([][]any, 0, len(lines))
	for _, l := range lines {
		segments = append(segments, []any{
			l.Username, label(l), l.TariffName, day(l.FromDate), day(l.ToDate.In(loc).AddDate(0, 0, -1)),
			l.Days, l.DaysInPeriod, sum(l.MonthlyPrice), sum(l.Amount),
		})
	}
	if err := sheet(tx.segmentSheet, []float64{24, 48, 20, 12, 12, 8, 16, 16, 14}, tx.segments, segments); err != nil {
		return nil, err
	}
	return f.WriteToBuffer()
}
