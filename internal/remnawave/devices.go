package remnawave

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

const (
	pathUserDevices  = "/api/hwid/devices/%d"
	pathDeviceDelete = "/api/hwid/devices/delete"
)

// Device is HwidUserDeviceSchema (fields we use; the request IP is left out
// on purpose). The panel sends null for what a client app didn't report.
type Device struct {
	HWID        string    `json:"hwid"`
	Platform    string    `json:"platform"`
	OSVersion   string    `json:"osVersion"`
	DeviceModel string    `json:"deviceModel"`
	UserAgent   string    `json:"userAgent"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// UserDevices lists the HWID devices registered for a user.
func (c *Client) UserDevices(ctx context.Context, userID int) ([]Device, error) {
	out, err := call[struct {
		Devices []Device `json:"devices"`
	}](ctx, c, http.MethodGet, fmt.Sprintf(pathUserDevices, userID), nil, nil)
	if err != nil {
		return nil, fmt.Errorf("devices of user %d: %w", userID, err)
	}
	return out.Devices, nil
}

// DeleteUserDevice frees the slot a device occupies.
func (c *Client) DeleteUserDevice(ctx context.Context, userID int, hwid string) error {
	body := struct {
		UserID int    `json:"userId"`
		HWID   string `json:"hwid"`
	}{userID, hwid}
	if _, err := call[struct{}](ctx, c, http.MethodPost, pathDeviceDelete, nil, body); err != nil {
		return fmt.Errorf("delete a device of user %d: %w", userID, err)
	}
	return nil
}
