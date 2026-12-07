package billing

import (
	"context"

	"remna-control/internal/audit"
	"remna-control/internal/remnawave"
)

// Devices lists the HWID devices of a subscription's or add-on's user; an
// item without one has none.
func (s *Service) Devices(ctx context.Context, kind string, id int) ([]remnawave.Device, error) {
	t, err := s.loadTarget(ctx, kind, id)
	if err != nil {
		return nil, err
	}
	if t.rwUserID == nil {
		return nil, nil
	}
	return s.rw.UserDevices(ctx, *t.rwUserID)
}

// DeleteDevice unlinks one device from a subscription's or add-on's user.
func (s *Service) DeleteDevice(ctx context.Context, kind string, id int, hwid string) error {
	t, err := s.loadTarget(ctx, kind, id)
	if err != nil {
		return err
	}
	if t.rwUserID == nil {
		return ErrNotLinked
	}
	err = s.rw.DeleteUserDevice(ctx, *t.rwUserID, hwid)
	audit.Log(ctx, s.db, "rw.device_delete", kind, id, map[string]any{"hwid": hwid}, err)
	return err
}
