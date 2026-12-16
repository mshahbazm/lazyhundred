// Package mails is the email we send. Account email goes through Mailroom
// (our own mail service): the copy lives there as templates, and we send a
// template's name and its data.
package mails

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"go.laravel.com/httpclient"
	"go.laravel.com/mail"
)

// Template names the Mailroom template that supplies an email's copy, and the
// data it needs (keys match the template in Mailroom). Only the mailroom
// transport reads it.
type Template struct {
	Name string         `json:"name"`
	Data map[string]any `json:"data"`
	// Locale is empty for Mailroom's choice: the person's stored language,
	// else English.
	Locale string `json:"locale,omitzero"`
}

type sendBody struct {
	Template string         `json:"template"`
	To       string         `json:"to"`
	Locale   string         `json:"locale,omitzero"`
	Data     map[string]any `json:"data"`
}

func (Template) TransportOption() string { return "mailroom.template" }

// Mailroom sends through Mailroom's HTTP API (POST /v1/send). Without a key
// (development) it writes the email to the log instead, code and all.
type Mailroom struct {
	URL string
	Key string
}

// ErrNotSent means Mailroom didn't send the email: it failed, or the address
// won't take our email (it bounced or complained).
var ErrNotSent = errors.New("email not sent")

type sendResult struct {
	Status string `json:"status"`
	Error  struct {
		Code string `json:"code"`
	} `json:"error"`
}

func (m Mailroom) Send(ctx context.Context, email *mail.Email) error {
	template, ok, err := email.Option[Template]()
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("mailroom: %s has no Template option", email.MailableName)
	}
	for _, to := range email.To {
		if err := m.send(ctx, template, to.Email); err != nil {
			return err
		}
	}
	return nil
}

func (m Mailroom) send(ctx context.Context, template Template, to string) error {
	if m.Key == "" {
		slog.InfoContext(ctx, "Email not sent: no MAILROOM_API_KEY.", "template", template.Name, "to", to, "data", template.Data)
		return nil
	}
	// An empty locale is left out (omitzero), so Mailroom picks one.
	res, err := httpclient.Token(m.Key).
		Timeout(15*time.Second).
		JSON(sendBody{Template: template.Name, To: to, Locale: template.Locale, Data: template.Data}).
		Post(ctx, strings.TrimRight(m.URL, "/")+"/v1/send")
	if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrNotSent, template.Name, err)
	}
	result, _ := res.JSON[sendResult]()
	if !res.Successful() || result.Status != "sent" {
		// Status and Mailroom's error code only: its reason may name the address.
		return fmt.Errorf("%w: %s (%d %s %s)", ErrNotSent, template.Name, res.Status, result.Status, result.Error.Code)
	}
	return nil
}
