package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"remna-control/ent"
	"remna-control/ent/auditlog"
	"remna-control/internal/billing"
	"remna-control/internal/remnawave"
	"remna-control/internal/settings"
)

// deviceFixture is a linked and an unlinked subscription over a fake
// Remnawave that records every request it gets.
func deviceFixture(t *testing.T) (app *fiber.App, db *ent.Client, linked, unlinked int, seen *[]string) {
	t.Helper()
	ctx := context.Background()
	db = openDB(t)
	seen = &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*seen = append(*seen, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(b)))
		_, _ = w.Write([]byte(`{"response":{"total":1,"devices":[{"hwid":"abc","platform":"iOS","osVersion":null,
			"deviceModel":"iPhone","userAgent":null,"requestIp":"1.2.3.4",
			"createdAt":"2026-11-01T10:00:00.000Z","updatedAt":"2026-12-01T10:00:00.000Z"}]}}`))
	}))
	t.Cleanup(srv.Close)

	c := db.Customer.Create().SetName("Alice").SaveX(ctx)
	u := db.RwUser.Create().SetID(77).SetUsername("alice").SaveX(ctx)
	linked = db.Subscription.Create().SetCustomerID(c.ID).SetRwUserID(u.ID).SaveX(ctx).ID
	unlinked = db.Subscription.Create().SetCustomerID(c.ID).SaveX(ctx).ID

	h := &Handlers{DB: db, Billing: billing.New(db, remnawave.NewClient(srv.URL, "tok", ""), settings.New(db))}
	app = testApp()
	app.Get("/items/:kind/:id/devices", h.ListDevices)
	app.Post("/items/:kind/:id/devices/delete", h.DeleteDevice)
	return app, db, linked, unlinked, seen
}

func send(t *testing.T, app *fiber.App, method, path, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

func devicesPath(id int) string { return "/items/subscription/" + strconv.Itoa(id) + "/devices" }

func TestListDevices(t *testing.T) {
	app, _, linked, unlinked, seen := deviceFixture(t)

	code, body := send(t, app, "GET", devicesPath(linked), "")
	var got []map[string]any
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil || len(got) != 1 {
		t.Fatalf("linked: %d %s", code, body)
	}
	var keys []string
	for k := range got[0] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"created_at", "device_model", "hwid", "os_version", "platform", "updated_at", "user_agent"}
	if !slices.Equal(keys, want) {
		t.Fatalf("keys: %v", keys)
	}

	*seen = nil
	if code, body := send(t, app, "GET", devicesPath(unlinked), ""); code != 200 || body != "[]" || len(*seen) != 0 {
		t.Fatalf("unlinked: %d %s %v", code, body, *seen)
	}
	if code, body := send(t, app, "GET", devicesPath(999), ""); code != 404 {
		t.Fatalf("unknown id: %d %s", code, body)
	}
}

func TestDeleteDevice(t *testing.T) {
	app, db, linked, unlinked, seen := deviceFixture(t)
	path := devicesPath(linked) + "/delete"

	if code, body := send(t, app, "POST", path, `{"hwid":""}`); code != 400 || len(*seen) != 0 {
		t.Fatalf("empty hwid: %d %s %v", code, body, *seen)
	}
	if code, body := send(t, app, "POST", devicesPath(unlinked)+"/delete", `{"hwid":"abc"}`); code != 400 || len(*seen) != 0 {
		t.Fatalf("unlinked: %d %s %v", code, body, *seen)
	}
	if code, body := send(t, app, "POST", path, `{"hwid":"abc"}`); code != 204 {
		t.Fatalf("delete: %d %s", code, body)
	}
	if want := []string{`POST /api/hwid/devices/delete {"userId":77,"hwid":"abc"}`}; !slices.Equal(*seen, want) {
		t.Fatalf("remnawave saw %v", *seen)
	}
	if n := db.AuditLog.Query().Where(auditlog.Action("rw.device_delete")).CountX(context.Background()); n != 1 {
		t.Fatalf("audit rows: %d", n)
	}
}
