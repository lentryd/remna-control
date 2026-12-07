package billing

import (
	"errors"
	"testing"
	"time"

	"remna-control/internal/remnawave"
)

// lapse puts the subscription's user a week past its expiry.
func (f *fixture) lapse(t *testing.T, rwUserID int) {
	t.Helper()
	past := f.now.AddDate(0, 0, -7)
	f.panel.users[rwUserID].ExpireAt = past
	f.panel.users[rwUserID].Status = remnawave.StatusExpired
	f.db.RwUser.UpdateOneID(rwUserID).SetExpireAt(past).SetStatus(remnawave.StatusExpired).SaveX(f.ctx)
}

func TestRenewExpiredOnAnotherTariff(t *testing.T) {
	f := setup(t)
	sub := f.provision(t, f.plain)
	f.lapse(t, *sub.RwUserID)

	q, err := f.svc.QuoteExtendOn(f.ctx, KindSubscription, sub.ID, f.premium, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if q.Amount != 25000 || q.TariffID != f.premium {
		t.Fatalf("quote = %+v", q)
	}

	res, err := f.svc.Extend(f.ctx, ExtendInput{Kind: KindSubscription, ID: sub.ID, TariffID: f.premium, Months: 1, Amount: q.Amount, AllowDebt: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.db.Subscription.GetX(f.ctx, sub.ID); got.TariffID == nil || *got.TariffID != f.premium {
		t.Fatalf("tariff = %v", got.TariffID)
	}
	u := f.panel.users[*sub.RwUserID]
	if u.Status != remnawave.StatusActive || !u.ExpireAt.Equal(f.now.AddDate(0, 1, 0)) || !res.To.Equal(u.ExpireAt) {
		t.Fatalf("user = %s until %s", u.Status, u.ExpireAt)
	}
	// the new tariff's add-on arrives with the new term
	sas := f.addons(t, sub.ID)
	if len(sas) != 1 || !sas[0].Included || !f.panel.users[*sas[0].RwUserID].ExpireAt.Equal(u.ExpireAt) {
		t.Fatalf("add-ons = %+v", sas)
	}
	if bal, _ := f.svc.Balance(f.ctx, f.customer); bal != -25000 {
		t.Errorf("balance = %d, want one charge of the new price", bal)
	}
}

func TestRenewOnAnotherTariffOnlyWhenExpired(t *testing.T) {
	f := setup(t)
	sub := f.provision(t, f.plain)

	if _, err := f.svc.QuoteExtendOn(f.ctx, KindSubscription, sub.ID, f.premium, 1, 0); !errors.Is(err, ErrNotExpired) {
		t.Fatalf("quote: %v", err)
	}
	// the cache may lag: the panel's own expiry decides at payment time
	f.db.RwUser.UpdateOneID(*sub.RwUserID).SetExpireAt(f.now.Add(-time.Hour)).SaveX(f.ctx)
	before := f.panel.users[*sub.RwUserID].ExpireAt
	res, err := f.svc.Extend(f.ctx, ExtendInput{Kind: KindSubscription, ID: sub.ID, TariffID: f.premium, Months: 1, Amount: 25000, AllowDebt: true})
	if err == nil || res.OK {
		t.Fatal("switched a running subscription")
	}
	if got := f.db.Subscription.GetX(f.ctx, sub.ID); *got.TariffID != f.plain {
		t.Errorf("tariff changed to %d", *got.TariffID)
	}
	if !f.panel.users[*sub.RwUserID].ExpireAt.Equal(before) {
		t.Error("term moved")
	}
	if bal, _ := f.svc.Balance(f.ctx, f.customer); bal != 0 {
		t.Errorf("balance = %d", bal)
	}
}

func TestRenewOnAnotherTariffRefusals(t *testing.T) {
	f := setup(t)
	sub := f.provision(t, f.plain)
	f.lapse(t, *sub.RwUserID)

	if _, err := f.svc.QuoteExtendOn(f.ctx, KindSubscription, sub.ID, f.white, 1, 0); err == nil {
		t.Error("an add-on tariff was accepted")
	}
	// the panel refuses: nothing changes and nothing is charged
	f.panel.failPatch = true
	if _, err := f.svc.Extend(f.ctx, ExtendInput{Kind: KindSubscription, ID: sub.ID, TariffID: f.premium, Months: 1, Amount: 25000, AllowDebt: true}); err == nil {
		t.Fatal("no error")
	}
	if got := f.db.Subscription.GetX(f.ctx, sub.ID); *got.TariffID != f.plain {
		t.Errorf("tariff stayed switched: %d", *got.TariffID)
	}
	if bal, _ := f.svc.Balance(f.ctx, f.customer); bal != 0 {
		t.Errorf("balance = %d", bal)
	}
}
