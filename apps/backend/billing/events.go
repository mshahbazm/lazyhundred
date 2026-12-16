package billing

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/stripe/stripe-go/v84"
	"github.com/stripe/stripe-go/v84/webhook"
	"go.laravel.com/db"

	"app/plans"
)

// WebhookEvents is also used by the Stripe provisioning command.
var WebhookEvents = []string{"checkout.session.completed", "checkout.session.async_payment_succeeded", "checkout.session.async_payment_failed",
	"invoice.paid", "invoice.payment_failed", "customer.subscription.created", "customer.subscription.updated",
	"customer.subscription.deleted", "customer.subscription.paused", "customer.subscription.resumed"}

var ErrSignature = errors.New("invalid stripe event")

// A signed event only tells us which customer to refresh. Read the current
// subscription under the same lock as checkout so duplicates and late events
// can neither extend a period nor reinstate an old subscription.
func (s *Stripe) Event(ctx context.Context, body []byte, sig string) error {
	if s == nil {
		return ErrUnavailable
	}
	if webhook.ValidatePayload(body, sig, s.secret) != nil {
		return ErrSignature
	}
	var event struct {
		Type string `json:"type"`
		Live bool   `json:"livemode"`
		Data struct {
			Object struct {
				Customer string `json:"customer"`
			} `json:"object"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &event) != nil {
		return ErrSignature
	}
	if event.Live != s.live {
		return nil
	}
	if !slices.Contains(WebhookEvents, event.Type) {
		return nil
	}
	c := event.Data.Object.Customer
	if c == "" {
		return nil
	}
	// Checkout, subscription and invoice notifications can arrive together.
	// Share one lookup until it starts reading Stripe. Later events need a
	// fresh lookup, even if the previous transaction is still committing.
	_, err, _ := s.refresh.Do(c, func() (any, error) {
		return nil, s.syncCustomer(ctx, c)
	})
	return err
}

func (s *Stripe) syncCustomer(ctx context.Context, c string) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	return db.Transaction(ctx, func(ctx context.Context) error {
		ids, err := db.Select[uuid.UUID](ctx, "select id from app.users where id=(select user_id from app.billing_accounts where customer_id=?) for update", c)
		if err != nil || len(ids) == 0 {
			return err
		}
		id := ids[0]
		s.refresh.Forget(c)
		list := &stripe.SubscriptionListParams{Customer: stripe.String(c)}
		list.AddExpand("data.latest_invoice")
		for sub, err := range s.client.V1Subscriptions.List(ctx, list) {
			if err != nil {
				return err
			}
			if sub.Items == nil || len(sub.Items.Data) != 1 {
				continue
			}
			item := sub.Items.Data[0]
			plan := plans.Weekly
			if !s.validPrice(item.Price, plan) {
				plan = plans.Monthly
			}
			if !s.validPrice(item.Price, plan) || item.Quantity != 1 {
				continue
			}
			// Never advance access into an unpaid period. Let the previous paid
			// period expire naturally while payment is being retried.
			if sub.Status == "past_due" || sub.Status == "incomplete" {
				return nil
			}
			if sub.Status != "active" {
				continue
			}
			if sub.LatestInvoice == nil || sub.LatestInvoice.Status != "paid" {
				return nil
			}
			end := item.CurrentPeriodEnd
			if sub.CancelAt > 0 {
				end = min(end, sub.CancelAt)
			}
			if end <= item.CurrentPeriodStart {
				return ErrUnavailable
			}
			if _, err = db.Exec(ctx, "update app.billing_accounts set subscription_id=? where user_id=?", sub.ID, id); err != nil {
				return err
			}
			_, err = db.Exec(ctx, `update app.users set plan=?,plan_started_at=?,plan_expires_at=?,updated_at=now() where id=?`, plans.SubscriptionCodes[plan], time.Unix(item.CurrentPeriodStart, 0), time.Unix(end, 0), id)
			return err
		}
		// Never remove a manual plan for someone who only opened Checkout.
		_, err = db.Exec(ctx, `update app.users set plan='free',plan_started_at=now(),plan_expires_at=null,updated_at=now()
   where id=? and plan in ('pass','starter') and exists(select 1 from app.billing_accounts where user_id=? and subscription_id is not null)`, id, id)
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, "update app.billing_accounts set subscription_id=null where user_id=?", id)
		return err
	})
}
