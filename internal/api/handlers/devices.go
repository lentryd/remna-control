package handlers

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"remna-control/internal/apperr"
)

type DeviceView struct {
	HWID        string    `json:"hwid"`
	Platform    string    `json:"platform"`
	OSVersion   string    `json:"os_version"`
	DeviceModel string    `json:"device_model"`
	UserAgent   string    `json:"user_agent"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ListDevices answers the HWID devices of a subscription or add-on.
func (h *Handlers) ListDevices(c *fiber.Ctx) error {
	kind, id, err := itemKind(c)
	if err != nil {
		return err
	}
	devices, err := h.Billing.Devices(c.UserContext(), kind, id)
	if err != nil {
		return badRequest(err)
	}
	out := make([]DeviceView, 0, len(devices))
	for _, d := range devices {
		out = append(out, DeviceView(d))
	}
	return c.JSON(out)
}

// DeleteDevice unlinks a device: POST {"hwid": "..."}. The id travels in the
// body because client apps choose it freely.
func (h *Handlers) DeleteDevice(c *fiber.Ctx) error {
	kind, id, err := itemKind(c)
	if err != nil {
		return err
	}
	var in struct {
		HWID string `json:"hwid"`
	}
	if err := bind(c, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.HWID) == "" {
		return apperr.New("devices.hwid_required", "hwid is required")
	}
	if err := h.Billing.DeleteDevice(c.UserContext(), kind, id, in.HWID); err != nil {
		return badRequest(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
