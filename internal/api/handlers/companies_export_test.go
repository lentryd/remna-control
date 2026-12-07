package handlers

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"remna-control/ent"
	appmiddleware "remna-control/internal/api/middleware"
)

func day(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }

func exportLine(member *int, username string, from, to time.Time, days int, amount int64) *ent.StatementLine {
	return &ent.StatementLine{
		MemberID: member, Username: username, TariffName: "Base", FromDate: from, ToDate: to,
		Days: days, DaysInPeriod: 30, MonthlyPrice: 5000, Amount: amount,
	}
}

func openXLSX(t *testing.T, r io.Reader) *excelize.File {
	t.Helper()
	f, err := excelize.OpenReader(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func rows(t *testing.T, f *excelize.File, sheet string, opts ...excelize.Options) [][]string {
	t.Helper()
	r, err := f.GetRows(sheet, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func buildXLSX(t *testing.T, total int64, lines []*ent.StatementLine, labels map[int]string, lang string) *excelize.File {
	t.Helper()
	st := &ent.CompanyStatement{PeriodFrom: day(11, 1), PeriodTo: day(12, 1), Total: total}
	buf, err := statementXLSX(st, lines, labels, lang, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	return openXLSX(t, bytes.NewReader(buf.Bytes()))
}

func TestStatementXLSXGroupsByEmployee(t *testing.T) {
	a := 1
	f := buildXLSX(t, 1167, []*ent.StatementLine{
		exportLine(&a, "aaa", day(11, 25), day(11, 26), 1, 167),
		exportLine(&a, "aaa", day(11, 26), day(12, 1), 5, 833),
		exportLine(nil, "gone", day(11, 30), day(12, 1), 1, 167),
	}, map[int]string{1: "Alex"}, "ru")

	raw := excelize.Options{RawCellValue: true}
	summary := rows(t, f, "Сотрудники", raw)
	want := [][]string{
		{"Пользователь", "Метка", "Дней", "Сумма"},
		{"aaa", "Alex", "6", "10"},
		{"gone", "", "1", "1.67"},
		{"Итого", "", "", "11.67"},
	}
	if !slices.EqualFunc(summary, want, slices.Equal[[]string]) {
		t.Errorf("summary = %q, want %q", summary, want)
	}
	segs := rows(t, f, "Отрезки")
	if len(segs) != 4 {
		t.Fatalf("segment rows = %q", segs)
	}
	// the last day is inclusive
	if want := []string{"aaa", "Alex", "Base", "25.11.2026", "25.11.2026", "1", "30", "50.00", "1.67"}; !slices.Equal(segs[1], want) {
		t.Errorf("first segment = %q, want %q", segs[1], want)
	}
	if got := rows(t, f, "Отрезки", raw)[1][3]; got != "46351" { // a real Excel date
		t.Errorf("raw From = %q", got)
	}
}

func TestStatementXLSXEnglishHeaders(t *testing.T) {
	f := buildXLSX(t, 0, nil, nil, "en")
	if got := rows(t, f, "Employees")[0]; !slices.Equal(got, []string{"User", "Label", "Days", "Amount"}) {
		t.Errorf("header = %q", got)
	}
	if got := rows(t, f, "Segments")[0]; len(got) != 9 || got[0] != "User" {
		t.Errorf("segments header = %q", got)
	}
}

func TestStatementXLSXLabelIsText(t *testing.T) {
	a := 1
	f := buildXLSX(t, 167, []*ent.StatementLine{exportLine(&a, "aaa", day(11, 30), day(12, 1), 1, 167)}, map[int]string{1: "=1+1"}, "ru")
	for _, sheet := range []string{"Сотрудники", "Отрезки"} {
		v, err := f.GetCellValue(sheet, "B2")
		if err != nil || v != "=1+1" {
			t.Errorf("%s B2 = %q %v", sheet, v, err)
		}
		if fm, _ := f.GetCellFormula(sheet, "B2"); fm != "" {
			t.Errorf("%s B2 became a formula %q", sheet, fm)
		}
	}
}

func TestStatementXLSXEmpty(t *testing.T) {
	f := buildXLSX(t, 0, nil, nil, "ru")
	if got := rows(t, f, "Сотрудники"); len(got) != 2 || got[1][0] != "Итого" {
		t.Errorf("summary = %q", got)
	}
	if got := rows(t, f, "Отрезки"); len(got) != 1 {
		t.Errorf("segments = %q", got)
	}
}

func TestExportCompanyStatement(t *testing.T) {
	e := newCompanyEnv(t)
	m := e.member(t, e.company, "ivanov", false)
	e.db.CompanyMember.UpdateOne(m).SetLabel("Ivan").ExecX(t.Context())
	statement := func(companyID int) int {
		st := e.db.CompanyStatement.Create().SetCompanyID(companyID).SetPeriodFrom(day(11, 1)).SetPeriodTo(day(12, 1)).
			SetDaysInPeriod(30).SetTotal(50000).SetGeneratedBy("system").SaveX(t.Context())
		e.db.StatementLine.Create().SetStatementID(st.ID).SetMemberID(m.ID).SetUsername("ivanov").SetTariffName("Base").
			SetFromDate(day(11, 1)).SetToDate(day(12, 1)).SetDays(30).SetDaysInPeriod(30).SetMonthlyPrice(50000).SetAmount(50000).SaveX(t.Context())
		return st.ID
	}
	own, foreign := statement(e.company), statement(e.otherCompany(t))

	e.app.Get("/companies/:id/statements/:sid/export", appmiddleware.RequireToken(e.db, "companies:statement_get"), e.h.ExportCompanyStatement)
	e.token(t, "vpc_admin8", nil, "companies:statement_get")
	e.token(t, "vpc_acme8", &e.company, "company:*")

	req := httptest.NewRequest("GET", "/companies/"+itoa(e.company)+"/statements/"+itoa(own)+"/export?lang=ru", nil)
	req.Header.Set("Authorization", "Bearer vpc_admin8")
	resp, err := e.app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export = %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Errorf("content type = %q", got)
	}
	if got, want := resp.Header.Get("Content-Disposition"), `attachment; filename="statement-`+itoa(e.company)+`-2026-11-01.xlsx"`; got != want {
		t.Errorf("disposition = %q, want %q", got, want)
	}
	if got := rows(t, openXLSX(t, resp.Body), "Сотрудники")[1]; got[0] != "ivanov" || got[1] != "Ivan" {
		t.Errorf("row = %q", got)
	}

	_, body := e.call(t, "vpc_acme8", "GET", "/company/statements/"+itoa(own), "")
	if line := body["lines"].([]any)[0].(map[string]any); line["label"] != "Ivan" {
		t.Errorf("line = %v", line)
	}
	code, body := e.call(t, "vpc_admin8", "GET", "/companies/"+itoa(e.company)+"/statements/"+itoa(foreign)+"/export", "")
	if code != http.StatusNotFound || body["code"] != "company.not_found" {
		t.Errorf("foreign statement = %d %v", code, body)
	}
}
