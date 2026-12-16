// bun run stripe:setup [--live --webhook]
// Only manage LazyHundred resources. Never change account defaults.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v84"

	"app/billing"
	"app/plans"
)

const productID = billing.ProductID
const appName = "lazyhundred"
const taxCode = "txcd_10103000" // Personal SaaS, required for Stripe Managed Payments.

func main() {
	live := flag.Bool("live", false, "provision live mode instead of the test sandbox")
	withWebhook := flag.Bool("webhook", false, "register the live LazyHundred endpoint")
	flag.Parse()
	path := ".env"
	if *live {
		path = "../../deploy/.env"
	} else if *withWebhook {
		fail("Use stripe listen locally. --webhook requires --live.")
	}
	data, err := os.ReadFile(path)
	if err != nil && (!os.IsNotExist(err) || *live) {
		fail("Cannot read " + path)
	}
	key := setting(data, "STRIPE_SECRET_KEY")
	if !*live && os.Getenv("STRIPE_SECRET_KEY") != "" {
		key = os.Getenv("STRIPE_SECRET_KEY")
	}
	mode := "test"
	if *live {
		mode = "live"
	}
	if !strings.HasPrefix(key, "sk_"+mode+"_") && !strings.HasPrefix(key, "rk_"+mode+"_") {
		fail("Expected a Stripe " + mode + " key in STRIPE_SECRET_KEY")
	}
	stripe.DefaultLeveledLogger = &stripe.LeveledLogger{Level: stripe.LevelNull}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client := stripe.NewClient(key)
	previous := product(ctx, client)
	week := price(ctx, client, plans.Weekly, "week")
	month := price(ctx, client, plans.Monthly, "month")
	config := portal(ctx, client, week, month)
	if config != previous {
		_, err = client.V1Products.Update(ctx, productID, &stripe.ProductUpdateParams{Metadata: map[string]string{billing.PortalMetadata: config}})
		check("Link dedicated portal", err)
	}
	fmt.Println("LazyHundred Pro product, weekly and monthly prices and portal ready in " + mode + " mode")
	if *withWebhook {
		webhook(ctx, client, path, data)
	}
}

func setting(data []byte, key string) string {
	for _, line := range strings.Split(string(data), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(k) == key {
			return strings.Trim(strings.TrimSpace(v), "\"'")
		}
	}
	return ""
}

const endpointURL = "https://api.lazyhundred.com/v1/stripe/webhook"

func webhook(ctx context.Context, c *stripe.Client, path string, data []byte) {
	events := stripe.StringSlice(billing.WebhookEvents)
	secret := setting(data, "STRIPE_WEBHOOK_SECRET")
	for w, err := range c.V1WebhookEndpoints.List(ctx, &stripe.WebhookEndpointListParams{}) {
		check("List endpoints", err)
		if w.URL != endpointURL {
			continue
		}
		if w.Metadata["app"] != appName || !w.Livemode {
			fail("A webhook with this URL already exists outside the LazyHundred setup")
		}
		if !strings.HasPrefix(secret, "whsec_") {
			fail("Restore the existing webhook signing secret in deploy/.env")
		}
		_, err = c.V1WebhookEndpoints.Update(ctx, w.ID, &stripe.WebhookEndpointUpdateParams{EnabledEvents: events, Disabled: stripe.Bool(false)})
		check("Update webhook", err)
		fmt.Println("Verified existing live webhook")
		return
	}
	if secret != "" {
		fail("Existing signing secret without matching live webhook. Check deploy/.env.")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".env.stripe-*")
	if err != nil {
		fail("Cannot write production configuration")
	}
	params := &stripe.WebhookEndpointCreateParams{URL: stripe.String(endpointURL), EnabledEvents: events, Description: stripe.String("LazyHundred Pro subscriptions"), Metadata: map[string]string{"app": appName}}
	params.SetIdempotencyKey("lazyhundred-pro-webhook-v1")
	w, err := c.V1WebhookEndpoints.Create(ctx, params)
	if err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		check("Register webhook", err)
	}
	if !w.Livemode || !strings.HasPrefix(w.Secret, "whsec_") {
		tmp.Close()
		os.Remove(tmp.Name())
		fail("Expected a live webhook signing secret")
	}
	// Only the creation response contains the secret. Never print it.
	lines := strings.Split(string(data), "\n")
	out := make([]string, 0, len(lines)+1)
	for _, line := range lines {
		k, _, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != "STRIPE_WEBHOOK_SECRET" {
			out = append(out, line)
		}
	}
	content := strings.TrimRight(strings.Join(out, "\n"), "\n") + "\nSTRIPE_WEBHOOK_SECRET=" + w.Secret + "\n"
	if _, err = tmp.WriteString(content); err != nil || tmp.Sync() != nil || tmp.Close() != nil {
		fail("Writing signing secret failed. Check " + tmp.Name())
	}
	current, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(current, data) || os.Rename(tmp.Name(), path) != nil {
		fail("Settings changed. Signing secret saved privately in " + tmp.Name())
	}
	fmt.Println("Registered live webhook and saved signing secret in deploy/.env")
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

// Keep secrets and Stripe payloads out of logs.
func check(action string, err error) {
	if err == nil {
		return
	}
	if e, ok := errors.AsType[*stripe.Error](err); ok {
		fail(fmt.Sprintf("%s failed (HTTP %d, %s %s, parameter %s, request %s)", action, e.HTTPStatusCode, e.Type, e.Code, e.Param, e.RequestID))
	}
	fail(action + " failed")
}

func product(ctx context.Context, client *stripe.Client) string {
	for prod, err := range client.V1Products.List(ctx, &stripe.ProductListParams{IDs: stripe.StringSlice([]string{productID})}) {
		check("List products", err)
		if !prod.Active || prod.Metadata["app"] != appName || prod.Name != "LazyHundred Pro" {
			fail("An incompatible product already uses ID " + productID)
		}
		if prod.TaxCode == nil || prod.TaxCode.ID == "" {
			_, err := client.V1Products.Update(ctx, productID, &stripe.ProductUpdateParams{TaxCode: stripe.String(taxCode)})
			check("Set LazyHundred product tax code", err)
		}
		return prod.Metadata[billing.PortalMetadata]
	}
	_, err := client.V1Products.Create(ctx, &stripe.ProductCreateParams{
		ID: stripe.String(productID), TaxCode: stripe.String(taxCode), Name: stripe.String("LazyHundred Pro"),
		Metadata: map[string]string{"app": appName},
	})
	check("Create product", err)
	return ""
}

func price(ctx context.Context, client *stripe.Client, interval plans.Interval, unit string) string {
	key := billing.LookupKey(interval)
	amount := int64(plans.Prices[interval])
	for p, err := range client.V1Prices.List(ctx, &stripe.PriceListParams{LookupKeys: stripe.StringSlice([]string{key})}) {
		check("List prices", err)
		if !p.Active || p.Product == nil || p.Product.ID != productID || p.Currency != "usd" || p.UnitAmount != amount ||
			p.BillingScheme != "per_unit" || p.Recurring == nil || string(p.Recurring.Interval) != unit ||
			p.Recurring.IntervalCount != 1 || p.Recurring.UsageType != "licensed" {
			fail("An incompatible Stripe price already uses lookup key " + key)
		}
		return p.ID
	}
	p, err := client.V1Prices.Create(ctx, &stripe.PriceCreateParams{
		Product: stripe.String(productID), LookupKey: stripe.String(key),
		Currency: stripe.String("usd"), UnitAmount: stripe.Int64(amount),
		Recurring: &stripe.PriceCreateRecurringParams{Interval: stripe.String(unit)},
		Metadata:  map[string]string{"app": appName},
	})
	check("Create price", err)
	return p.ID
}

func portal(ctx context.Context, client *stripe.Client, week, month string) string {
	// Version our own configuration instead of changing the account-wide default.
	version := "v1_" + week + "_" + month
	for p, err := range client.V1BillingPortalConfigurations.List(ctx, &stripe.BillingPortalConfigurationListParams{Active: stripe.Bool(true)}) {
		check("List portal configurations", err)
		if p.Metadata["app"] == appName && p.Metadata["version"] == version {
			return p.ID
		}
	}
	params := &stripe.BillingPortalConfigurationCreateParams{
		Name:     stripe.String("LazyHundred Pro"),
		Metadata: map[string]string{"app": appName, "version": version},
		BusinessProfile: &stripe.BillingPortalConfigurationCreateBusinessProfileParams{
			PrivacyPolicyURL:  stripe.String("https://lazyhundred.com/privacy"),
			TermsOfServiceURL: stripe.String("https://lazyhundred.com/terms"),
		},
		Features: &stripe.BillingPortalConfigurationCreateFeaturesParams{
			CustomerUpdate: &stripe.BillingPortalConfigurationCreateFeaturesCustomerUpdateParams{
				Enabled: stripe.Bool(true), AllowedUpdates: stripe.StringSlice([]string{"email", "address", "name", "tax_id"}),
			},
			InvoiceHistory:      &stripe.BillingPortalConfigurationCreateFeaturesInvoiceHistoryParams{Enabled: stripe.Bool(true)},
			PaymentMethodUpdate: &stripe.BillingPortalConfigurationCreateFeaturesPaymentMethodUpdateParams{Enabled: stripe.Bool(true)},
			SubscriptionCancel: &stripe.BillingPortalConfigurationCreateFeaturesSubscriptionCancelParams{
				Enabled: stripe.Bool(true), Mode: stripe.String("at_period_end"),
				CancellationReason: &stripe.BillingPortalConfigurationCreateFeaturesSubscriptionCancelCancellationReasonParams{
					Enabled: stripe.Bool(true), Options: stripe.StringSlice([]string{"too_expensive", "missing_features", "unused", "switched_service", "other"}),
				},
			},
			SubscriptionUpdate: &stripe.BillingPortalConfigurationCreateFeaturesSubscriptionUpdateParams{
				Enabled: stripe.Bool(true), DefaultAllowedUpdates: stripe.StringSlice([]string{"price", "promotion_code"}),
				Products: []*stripe.BillingPortalConfigurationCreateFeaturesSubscriptionUpdateProductParams{
					{Product: stripe.String(productID), Prices: stripe.StringSlice([]string{week, month})},
				},
				ProrationBehavior: stripe.String("always_invoice"),
				ScheduleAtPeriodEnd: &stripe.BillingPortalConfigurationCreateFeaturesSubscriptionUpdateScheduleAtPeriodEndParams{
					Conditions: []*stripe.BillingPortalConfigurationCreateFeaturesSubscriptionUpdateScheduleAtPeriodEndConditionParams{
						{Type: stripe.String("shortening_interval")},
					},
				},
			},
		},
	}
	params.SetIdempotencyKey(appName + "_" + version)
	p, err := client.V1BillingPortalConfigurations.Create(ctx, params)
	check("Create portal configuration", err)
	return p.ID
}
