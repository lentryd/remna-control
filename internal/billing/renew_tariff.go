package billing

import (
	"context"
	"log/slog"

	"remna-control/ent"
	"remna-control/ent/subscription"
	"remna-control/ent/tariff"
	"remna-control/internal/apperr"
	"remna-control/internal/audit"
)

// A lapsed subscription may come back on another tariff: the switch is part of
// the renewal, so one charge buys the new term on the new tariff. A running
// one changes tariffs through ChangeTariff, which accounts for the time left.

// renewalTariff resolves the tariff a renewal switches to; nil when t stays
// as it is.
func (s *Service) renewalTariff(ctx context.Context, t *target, tariffID int) (*ent.Tariff, error) {
	if tariffID == 0 || (t.kind == KindSubscription && tariffID == t.tariffID) {
		return nil, nil
	}
	if t.kind != KindSubscription {
		return nil, apperr.New("billing.base_tariff_required", "a subscription needs a base tariff")
	}
	tr, err := s.tariff(ctx, tariffID)
	if err != nil {
		return nil, err
	}
	if tr.Kind != tariff.KindBase || !tr.Active {
		return nil, apperr.New("billing.base_tariff_required", "a subscription needs a base tariff")
	}
	return tr, nil
}

// onTariff is the subscription as it would be on tr: a price override stays,
// as it does through a tariff change.
func (s *Service) onTariff(ctx context.Context, subID int, tr *ent.Tariff) (*target, error) {
	sub, err := s.db.Subscription.Query().Where(subscription.ID(subID)).WithRwUser().WithCustomer().Only(ctx)
	if err != nil {
		return nil, err
	}
	sub.TariffID, sub.Edges.Tariff = &tr.ID, tr
	return subTarget(sub), nil
}

// setTariff stores a subscription's tariff; 0 clears it.
func (s *Service) setTariff(ctx context.Context, subID, tariffID int) error {
	q := s.db.Subscription.UpdateOneID(subID)
	if tariffID == 0 {
		return q.ClearTariffID().Exec(ctx)
	}
	return q.SetTariffID(tariffID).Exec(ctx)
}

// afterSwitch brings the add-ons in line with the new tariff. The renewal has
// happened by now, so a failure is only recorded: reporting it would invite a
// second charge.
func (s *Service) afterSwitch(ctx context.Context, subID, tariffID int) {
	err := s.applyIncluded(ctx, subID, nil, false)
	audit.Log(ctx, s.db, "tariff.change", KindSubscription, subID, map[string]any{"tariff_id": tariffID, "on": "renewal"}, err)
	if err != nil {
		slog.Error("renewal on another tariff: add-ons", "subscription", subID, "error", err)
	}
}
