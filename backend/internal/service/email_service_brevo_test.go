//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSendEmailWithBrevoConfigUsesFixedEndpointAndExpectedPayload(t *testing.T) {
	var captured *http.Request
	var payload brevoSendEmailRequest
	svc := NewEmailService(nil, nil)
	svc.SetBrevoHTTPTransport(resendRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		captured = req
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &payload))
		return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader(`{"messageId":"<msg@brevo>"}`)), Header: make(http.Header)}, nil
	}))

	err := svc.SendEmailAlternative(context.Background(), "user@example.net", "Verify", "<p>Hello</p>", "Hello")
	require.ErrorIs(t, err, ErrEmailNotConfigured)

	err = svc.sendEmailWithBrevoAlternative(context.Background(), &BrevoConfig{APIKey: "xkeysib-test", From: "Velai <mail@example.com>", FromName: "自由的AI"}, "user@example.net", "Verify", "<p>Hello</p>", "Hello")
	require.NoError(t, err)
	require.Equal(t, "https://api.brevo.com/v3/smtp/email", captured.URL.String())
	require.Equal(t, "xkeysib-test", captured.Header.Get("api-key"))
	require.Equal(t, "application/json", captured.Header.Get("Content-Type"))
	require.Equal(t, "application/json", captured.Header.Get("Accept"))
	require.Equal(t, brevoEmailAddress{Email: "mail@example.com", Name: "自由的AI"}, payload.Sender)
	require.Equal(t, []brevoEmailAddress{{Email: "user@example.net"}}, payload.To)
	require.Equal(t, "Verify", payload.Subject)
	require.Equal(t, "<p>Hello</p>", payload.HTMLContent)
	require.Equal(t, "Hello", payload.TextContent)
}

func TestSendEmailWithBrevoConfigClassifiesErrorsWithoutProviderBody(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   string
	}{
		{http.StatusUnauthorized, "authentication or permission"},
		{http.StatusTooManyRequests, "rate limit"},
		{http.StatusUnprocessableEntity, "rejected"},
		{http.StatusBadGateway, "unavailable"},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			svc := NewEmailService(nil, nil)
			svc.SetBrevoHTTPTransport(resendRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(`{"message":"sensitive-brevo-detail"}`)), Header: make(http.Header)}, nil
			}))
			err := svc.SendEmailWithBrevoConfig(context.Background(), &BrevoConfig{APIKey: "xkeysib-test", From: "mail@example.com"}, "user@example.net", "Subject", "Body")
			require.Error(t, err)
			require.Contains(t, err.Error(), tc.want)
			require.NotContains(t, err.Error(), "sensitive-brevo-detail")
		})
	}
}

func TestSendEmailWithBrevoConfigRejectsInvalidAddressesBeforeHTTP(t *testing.T) {
	calls := 0
	svc := NewEmailService(nil, nil)
	svc.SetBrevoHTTPTransport(resendRoundTripperFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("unexpected request")
	}))
	err := svc.SendEmailWithBrevoConfig(context.Background(), &BrevoConfig{APIKey: "xkeysib-test", From: "bad"}, "user@example.net", "Subject", "Body")
	require.Error(t, err)
	require.Zero(t, calls)
}

func TestSendEmailWithBrevoConfigMapsTimeoutToSafeError(t *testing.T) {
	svc := NewEmailService(nil, nil)
	svc.SetBrevoHTTPTransport(resendRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return nil, context.DeadlineExceeded
	}))
	err := svc.SendEmailWithBrevoConfig(context.Background(), &BrevoConfig{APIKey: "xkeysib-test", From: "mail@example.com"}, "user@example.net", "Subject", "Body")
	require.Error(t, err)
	require.Contains(t, err.Error(), "timed out")
	require.NotContains(t, err.Error(), "xkeysib-test")
}

func TestGetBrevoConfigDecryptsStoredKeyAndCheckConfigured(t *testing.T) {
	repo := &resendSettingsTestRepository{values: map[string]string{
		SettingKeyEmailProvider: EmailProviderBrevo,
		SettingKeyBrevoAPIKey:   "encrypted:xkeysib-test",
		SettingKeySMTPFrom:      "mail@example.com",
		SettingKeySMTPFromName:  "自由的AI",
	}}
	svc := NewEmailService(repo, nil)
	svc.SetSecretEncryptor(resendTestEncryptor{})
	require.NoError(t, svc.CheckConfigured(context.Background()))
	config, err := svc.GetBrevoConfig(context.Background())
	require.NoError(t, err)
	require.Equal(t, "xkeysib-test", config.APIKey)
	require.Equal(t, "mail@example.com", config.From)
	require.Equal(t, "自由的AI", config.FromName)
}
