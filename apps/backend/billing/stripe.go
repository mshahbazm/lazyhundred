// Package billing owns the Stripe customer linked to each account. Only the
// server picks a price. A browser return from Checkout never grants access.
package billing

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/stripe/stripe-go/v84"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"golang.org/x/sync/singleflight"

	"app/plans"
)

const ProductID = "lazyhundred_pro"
const PortalMetadata = "lazyhundred_portal"

const UltraProductID = "lazyhundred_ultra"

func ProductFor(offer plans.Offer) string {
	if offer.Plan == plans.Ultra {
		return UltraProductID
	}
	return ProductID
}

func LookupKey(offer plans.Offer) string {
	key := ProductFor(offer) + "_" + string(offer.Interval)
	if offer.Code == "pass" || offer.Code == "starter" {
		return key
	}
	return key + "_" + strconv.Itoa(offer.Cents)
}

func Unit(offer plans.Offer) string {
	if offer.Interval == plans.Weekly {
		return "week"
	}
	return "month"
}

type Stripe struct {
	refresh        singleflight.Group
	client         *stripe.Client
	secret, appURL string
	live           bool
}

func New(env *config.Env, appURL string) *Stripe {
	key, secret := env.String("STRIPE_SECRET_KEY", ""), env.String("STRIPE_WEBHOOK_SECRET", "")
	// Do not accidentally start test checkouts in production or real ones locally.
	live := config.Environment(env.String("APP_ENV", string(config.Production))) == config.Production
	mode := "test"
	if live {
		mode = "live"
	}
	if !strings.HasPrefix(key, "sk_"+mode+"_") && !strings.HasPrefix(key, "rk_"+mode+"_") {
		return nil
	}
	if !strings.HasPrefix(secret, "whsec_") {
		return nil
	}
	return &Stripe{client: stripe.NewClient(key), secret: secret, appURL: appURL, live: live}
}

var ErrUnavailable = errors.New("billing unavailable")

func customer(ctx context.Context, id uuid.UUID) (string, error) {
	return db.SelectOne[string](ctx, "select coalesce((select customer_id from app.billing_accounts where user_id = ?),'')", id)
}

func HasCustomer(ctx context.Context, id uuid.UUID) (bool, error) {
	c, err := customer(ctx, id)
	return c != "", err
}

func HasSubscription(ctx context.Context, id uuid.UUID) (bool, error) {
	return db.SelectOne[bool](ctx, "select exists(select 1 from app.billing_accounts where user_id=? and subscription_id is not null)", id)
}

func (s *Stripe) Portal(ctx context.Context, id uuid.UUID) (string, error) {
	if s == nil {
		return "", ErrUnavailable
	}
	c, err := customer(ctx, id)
	if err != nil {
		return "", err
	}
	if c == "" {
		return "", ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	product, err := s.client.V1Products.Retrieve(ctx, ProductID, nil)
	if err != nil {
		return "", err
	}
	config := product.Metadata[PortalMetadata]
	if !strings.HasPrefix(config, "bpc_") {
		return "", ErrUnavailable
	}
	portal, err := s.client.V1BillingPortalSessions.Create(ctx, &stripe.BillingPortalSessionCreateParams{
		Configuration: stripe.String(config), Locale: stripe.String("auto"),
		Customer: stripe.String(c), ReturnURL: stripe.String(s.appURL + "/app/settings?billing=return"),
	})
	if err != nil {
		return "", err
	}
	return portal.URL, nil
}

func (s *Stripe) validPrice(p *stripe.Price, offer plans.Offer) bool {
	return p != nil && p.Livemode == s.live && p.Product != nil && p.Product.ID == ProductFor(offer) &&
		p.LookupKey == LookupKey(offer) && p.Currency == "usd" &&
		p.UnitAmount == int64(offer.Cents) && p.BillingScheme == "per_unit" &&
		p.Recurring != nil && string(p.Recurring.Interval) == Unit(offer) &&
		p.Recurring.IntervalCount == 1 && p.Recurring.UsageType == "licensed"
}

func (s *Stripe) subscriptionCode(p *stripe.Price) plans.Plan {
	for code, offer := range plans.Subscriptions {
		if s.validPrice(p, offer) {
			return code
		}
	}
	return ""
}

// Serialize checkout against another tab, a webhook and account deletion.
// Close abandoned sessions before offering a different interval so two
// browser windows cannot each start a subscription.
func (s *Stripe) Checkout(ctx context.Context, id uuid.UUID, choice string) (string, error) {
	offer, ok := plans.Offers[choice]
	if s == nil || !ok {
		return "", ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var price *stripe.Price
	for p, err := range s.client.V1Prices.List(ctx, &stripe.PriceListParams{
		LookupKeys: stripe.StringSlice([]string{LookupKey(offer)}), Active: stripe.Bool(true),
	}) {
		if err != nil {
			return "", err
		}
		price = p
		break
	}
	if !s.validPrice(price, offer) || !price.Active {
		return "", ErrUnavailable
	}
	var target string
	err := db.Transaction(ctx, func(ctx context.Context) error {
		type buyer struct {
			Email     string     `db:"email"`
			Plan      plans.Plan `db:"plan"`
			ExpiresAt *time.Time `db:"plan_expires_at"`
		}
		u, err := db.SelectOne[buyer](ctx, "select email,plan,plan_expires_at from app.users where id=? for update", id)
		if err != nil {
			return err
		}
		if active := (plans.Dates{Plan: u.Plan, ExpiresAt: u.ExpiresAt}).At(date.Now(ctx)); active.Plan != plans.Free {
			if active.Interval != "" {
				target, err = s.Portal(ctx, id)
				return err
			}
			return ErrUnavailable
		}
		c, err := customer(ctx, id)
		if err != nil {
			return err
		}
		if c == "" {
			params := &stripe.CustomerCreateParams{
				Email: stripe.String(u.Email), Metadata: map[string]string{"app": "lazyhundred", "userId": id.String()},
			}
			params.SetIdempotencyKey("lazyhundred-customer-" + id.String())
			created, err := s.client.V1Customers.Create(ctx, params)
			if err != nil {
				return err
			}
			c = created.ID
			if _, err = db.Exec(ctx, "insert into app.billing_accounts(user_id,customer_id) values(?,?)", id, c); err != nil {
				return err
			}
		}
		for session, err := range s.client.V1CheckoutSessions.List(ctx, &stripe.CheckoutSessionListParams{Customer: stripe.String(c), Status: stripe.String("open")}) {
			if err != nil {
				return err
			}
			if session.Mode != "subscription" {
				continue
			}
			if _, err = s.client.V1CheckoutSessions.Expire(ctx, session.ID, nil); err != nil {
				return err
			}
		}
		for sub, err := range s.client.V1Subscriptions.List(ctx, &stripe.SubscriptionListParams{Customer: stripe.String(c)}) {
			if err != nil {
				return err
			}
			if sub.Status != "incomplete_expired" && sub.Status != "canceled" {
				target, err = s.Portal(ctx, id)
				return err
			}
		}
		session, err := s.client.V1CheckoutSessions.Create(ctx, &stripe.CheckoutSessionCreateParams{
			Mode: stripe.String("subscription"), Customer: stripe.String(c),
			ClientReferenceID: stripe.String(id.String()), Locale: stripe.String("auto"),
			AllowPromotionCodes: stripe.Bool(true),
			BrandingSettings: &stripe.CheckoutSessionCreateBrandingSettingsParams{
				DisplayName: stripe.String("LazyHundred"), ButtonColor: stripe.String("#0b63e5"), BorderStyle: stripe.String("rounded"),
			},
			SubscriptionData: &stripe.CheckoutSessionCreateSubscriptionDataParams{
				Metadata: map[string]string{"app": "lazyhundred", "userId": id.String()},
			},
			LineItems:  []*stripe.CheckoutSessionCreateLineItemParams{{Price: stripe.String(price.ID), Quantity: stripe.Int64(1)}},
			SuccessURL: stripe.String(s.appURL + "/app/pro?return=1"), CancelURL: stripe.String(s.appURL + "/app/pro?plan=" + choice),
		})
		if err != nil {
			return err
		}
		target = session.URL
		return nil
	})
	return target, err
}

// DeleteCustomer is called with the user locked, before deleting the link.
// A Stripe customer belongs only to this user. Its deletion stops renewals.
func (s *Stripe) DeleteCustomer(ctx context.Context, id uuid.UUID) error {
	c, err := customer(ctx, id)
	if err != nil || c == "" {
		return err
	}
	if s == nil {
		return ErrUnavailable
	}
	_, err = s.client.V1Customers.Delete(ctx, c, nil)
	// A lost response or a rolled-back local transaction can leave the
	// remote customer deleted. Confirm that state before removing our link.
	var stripeErr *stripe.Error
	if errors.As(err, &stripeErr) && stripeErr.Code == stripe.ErrorCodeResourceMissing {
		deleted, lookupErr := s.client.V1Customers.Retrieve(ctx, c, nil)
		if lookupErr == nil && deleted.Deleted {
			return nil
		}
	}
	return err
}
