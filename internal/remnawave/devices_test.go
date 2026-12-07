package remnawave

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUserDevices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/hwid/devices/7" || r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("request: %s %s %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"response":{"total":1,"devices":[{"hwid":"abc","userId":7,"platform":null,"osVersion":"18.1",
			"deviceModel":"iPhone16,1","userAgent":"Happ","requestIp":"1.2.3.4",
			"createdAt":"2026-11-01T10:00:00.000Z","updatedAt":"2026-12-01T10:00:00.000Z"}]}}`))
	}))
	defer srv.Close()

	got, err := NewClient(srv.URL, "tok", "").UserDevices(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].HWID != "abc" || got[0].DeviceModel != "iPhone16,1" || got[0].Platform != "" ||
		got[0].OSVersion != "18.1" || got[0].UpdatedAt.IsZero() {
		t.Fatalf("devices: %+v", got)
	}
}

func TestDeleteUserDevice(t *testing.T) {
	var body struct {
		UserID int    `json:"userId"`
		HWID   string `json:"hwid"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/hwid/devices/delete" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(`{"response":{"total":0,"devices":[]}}`))
	}))
	defer srv.Close()

	if err := NewClient(srv.URL, "tok", "").DeleteUserDevice(context.Background(), 7, "abc"); err != nil {
		t.Fatal(err)
	}
	if body.UserID != 7 || body.HWID != "abc" {
		t.Fatalf("body: %+v", body)
	}
}
