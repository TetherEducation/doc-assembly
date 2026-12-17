package documenso

import (
	"context"
	"testing"
	"time"

	"github.com/TetherEducation/doc-assembly/core/internal/core/entity"
	"github.com/TetherEducation/doc-assembly/core/internal/core/port"
)

func parseWebhook(t *testing.T, body string) *port.WebhookEvent {
	t.Helper()
	adapter, err := New(&Config{APIKey: "api_test", BaseURL: "https://sign.example.test"})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	event, err := adapter.ParseWebhook(context.Background(), &port.ParseWebhookRequest{Body: []byte(body)})
	if err != nil {
		t.Fatalf("ParseWebhook() error = %v", err)
	}
	return event
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.UTC()
}

// Signer 2's webhook lists signer 1 as SIGNED too. The event belongs to signer
// 2, and both signers' own times come through (tools-team-signing#35).
func TestParseWebhookCreditsTheLatestSignerAndKeepsEveryTime(t *testing.T) {
	event := parseWebhook(t, `{"event":"DOCUMENT_SIGNED","payload":{"id":7,"externalId":"doc:attempt","recipients":[
		{"id":11,"signingStatus":"SIGNED","signedAt":"2026-10-30T17:13:42.000Z"},
		{"id":12,"signingStatus":"SIGNED","signedAt":"2026-10-30T17:14:09.123Z"}]}}`)

	if event.ProviderRecipientID != "12" {
		t.Fatalf("ProviderRecipientID = %q, want the latest signer 12", event.ProviderRecipientID)
	}
	if len(event.Recipients) != 2 {
		t.Fatalf("Recipients = %+v, want 2", event.Recipients)
	}
	want := map[string]time.Time{
		"11": mustTime(t, "2026-10-30T17:13:42Z"),
		"12": mustTime(t, "2026-10-30T17:14:09.123Z"),
	}
	for _, r := range event.Recipients {
		if !r.Signed || r.SignedAt == nil || !r.SignedAt.Equal(want[r.ProviderRecipientID]) {
			t.Fatalf("recipient %s = signed %v at %v, want %v", r.ProviderRecipientID, r.Signed, r.SignedAt, want[r.ProviderRecipientID])
		}
	}
}

func TestParseWebhookFirstSignerOnly(t *testing.T) {
	event := parseWebhook(t, `{"event":"DOCUMENT_SIGNED","payload":{"id":7,"recipients":[
		{"id":11,"signingStatus":"SIGNED","signedAt":"2026-10-30T15:59:12Z"},
		{"id":12,"signingStatus":"NOT_SIGNED","signedAt":null}]}}`)

	if event.ProviderRecipientID != "11" {
		t.Fatalf("ProviderRecipientID = %q, want 11", event.ProviderRecipientID)
	}
	if r := event.Recipients[1]; r.Signed || r.SignedAt != nil {
		t.Fatalf("signer 2 = %+v, want not signed and no time", r)
	}
}

// Earlier behaviour is kept when the provider's time can't be read: the first
// signer listed gets the event.
func TestParseWebhookUnreadableTimeFallsBackToFirstSigner(t *testing.T) {
	event := parseWebhook(t, `{"event":"DOCUMENT_SIGNED","payload":{"id":7,"recipients":[
		{"id":11,"signingStatus":"SIGNED","signedAt":"yesterday"},
		{"id":12,"signingStatus":"SIGNED","signedAt":"also yesterday"}]}}`)

	if event.ProviderRecipientID != "11" {
		t.Fatalf("ProviderRecipientID = %q, want 11", event.ProviderRecipientID)
	}
	if event.Recipients[0].SignedAt != nil {
		t.Fatalf("an unreadable time must not be guessed: %+v", event.Recipients[0])
	}
}

// Minimal synthetic version of the published DOCUMENT_SENT example. Neither
// the document update time nor the envelope timestamp is a recipient sentAt.
// https://github.com/documenso/documenso/blob/995552ad0c9a1864037315faaa77c1f60dcdbdc7/apps/docs/content/docs/developers/webhooks/events.mdx#L201-L284
func TestDocumentSentWithoutRecipientTime(t *testing.T) {
	event := parseWebhook(t, `{"event":"DOCUMENT_SENT","createdAt":"2026-01-02T09:00:00Z",
		"payload":{"id":12,"updatedAt":"2026-01-02T08:59:59Z",
		"documentMeta":{"distributionMethod":"EMAIL"},
		"recipients":[{"id":34,"role":"SIGNER","signedAt":null,
			"readStatus":"NOT_OPENED","signingStatus":"NOT_SIGNED","sendStatus":"SENT"}]}}`)
	if len(event.Recipients) != 1 || event.Recipients[0].Send == nil || event.Recipients[0].Send.SentAt != nil {
		t.Fatalf("expected a send acknowledgement without a recipient timestamp")
	}
}

func TestPerRecipientSendRequiresProviderConfirmation(t *testing.T) {
	event := parseWebhook(t, `{"event":"DOCUMENT_SENT","payload":{"id":7,"recipients":[
        {"id":11,"sendStatus":"SENT","sentAt":"2026-10-30T12:06:58-05:00","signingStatus":"SIGNED","signedAt":"2026-10-30T17:13:42Z"},
        {"id":12,"sendStatus":"NOT_SENT","sentAt":"2026-10-30T17:06:58Z"},
        {"id":13,"sendStatus":"SENT","sentAt":"bad"},
        {"id":14,"signingStatus":"SIGNED"},
        {"id":15,"sendStatus":"SENT"}
    ]}}`)
	results, _, _ := processRecipients([]recipientResponse{
		{ID: 11, SendStatus: "SENT", SentAt: "2026-10-30T12:06:58-05:00", SignedAt: "2026-10-30T17:13:42Z"},
		{ID: 12, SendStatus: "NOT_SENT", SentAt: "2026-10-30T17:06:58Z"},
		{ID: 13, SendStatus: "SENT", SentAt: "bad"},
		{ID: 14, Status: "SENT"},
		{ID: 15, SendStatus: "SENT"},
	})
	want := mustTime(t, "2026-10-30T17:06:58Z")
	if len(event.Recipients) != 5 || len(results) != 5 {
		t.Fatal("missing recipient states")
	}
	for i, r := range results {
		for _, s := range []*entity.RecipientSend{event.Recipients[i].Send, r.Send} {
			switch i {
			case 0:
				if s == nil || s.SentAt == nil || !s.SentAt.Equal(want) {
					t.Fatalf("wrong send time for signer 1: %v", s)
				}
			case 1, 3:
				if s != nil {
					t.Errorf("recipient %d lacks send confirmation", i)
				}
			case 2, 4:
				if s == nil || s.SentAt != nil {
					t.Errorf("recipient %d: expect a send without a timestamp", i)
				}
			}
		}
	}
}
