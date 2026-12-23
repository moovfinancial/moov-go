package mhooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/moovfinancial/moov-go/pkg/moov"
)

func TestParseEvent(t *testing.T) {
	var (
		timestamp = "2024-04-26T21:20:55Z"
		secret    = "my-webhook-signing-secret"
		signature = "6231d03752de6963087e6aea1c78a27a0617b6df1c071195f30ed85defe34e02fd0bf3995949fe12dafd747c42de9cfae03b8aafcf69cceba5495f4c7b719d82"

		testPing = TestPing{
			Ping: true,
		}

		accountCreated = AccountCreated{
			AccountID: uuid.NewString(),
		}

		transferCreated = TransferCreated{
			AccountID:  accountCreated.AccountID,
			TransferID: uuid.NewString(),
			Status:     moov.TransferStatus_Created,
		}
	)
	createdOn, err := time.Parse(time.RFC3339, timestamp)
	require.NoError(t, err)

	authorizationExpiring := AuthorizationExpiring{
		MerchantAccountID: uuid.NewString(),
		PartnerAccountID:  uuid.NewString(),
		AuthorizationID:   uuid.NewString(),
		ExpiresOn:         createdOn,
	}

	paymentLinkCreated := PaymentLinkCreated{
		Code:              "HZwnSJDhob",
		PartnerAccountID:  "3b5c0f7e-6f0a-4b5e-9d53-0c1d7a0f2f11",
		MerchantAccountID: "a1c6de0b-58f4-4f5e-8a2c-7e1f64f0c922",
		PaymentLinkType:   moov.PaymentLinkType_Payment,
		Status:            moov.PaymentLinkStatus_Active,
	}

	paymentLinkUpdated := PaymentLinkUpdated{
		Code:              "HZwnSJDhob",
		PartnerAccountID:  "3b5c0f7e-6f0a-4b5e-9d53-0c1d7a0f2f11",
		MerchantAccountID: "a1c6de0b-58f4-4f5e-8a2c-7e1f64f0c922",
		PaymentLinkType:   moov.PaymentLinkType_Payment,
		Status:            moov.PaymentLinkStatus_Used,
		Uses:              1,
		TransferID:        moov.PtrOf("f2f0a3de-0a6b-4a0e-8f5b-5f3a3e9c7d33"),
	}

	// Initialize the HTTP handler func for the target webhook URL
	webhookHandlerFunc := func(w http.ResponseWriter, r *http.Request) {
		event, err := ParseEvent(r, secret)
		require.NoError(t, err)

		//nolint:exhaustive
		switch event.EventType {
		case EventTypeTestPing:
			got, err := event.TestPing()
			require.NoError(t, err)

			t.Log("Got TestPing webhook")
			require.Equal(t, testPing, *got)
		case EventTypeAccountCreated:
			got, err := event.AccountCreated()
			require.NoError(t, err)

			t.Logf("Got AccountCreated webhook with accountID=%v", got.AccountID)
			require.Equal(t, accountCreated, *got)
		case EventTypeTransferCreated:
			got, err := event.TransferCreated()
			require.NoError(t, err)

			t.Logf("Got TransferCreated webhook with transferID=%v\n", got.TransferID)
			require.Equal(t, transferCreated, *got)
		case EventTypeAuthorizationExpiring:
			got, err := event.AuthorizationExpiring()
			require.NoError(t, err)

			t.Logf("Got AuthorizationExpiring webhook with authorizationID=%v", got.AuthorizationID)
			require.Equal(t, authorizationExpiring, *got)
		case EventTypePaymentLinkCreated:
			got, err := event.PaymentLinkCreated()
			require.NoError(t, err)

			t.Logf("Got PaymentLinkCreated webhook with code=%v", got.Code)
			require.Equal(t, paymentLinkCreated, *got)
		case EventTypePaymentLinkUpdated:
			got, err := event.PaymentLinkUpdated()
			require.NoError(t, err)

			t.Logf("Got PaymentLinkUpdated webhook with code=%v", got.Code)
			require.Equal(t, paymentLinkUpdated, *got)
		default:
			require.FailNow(t, "unexpected event type: %v", event.EventType)
		}

		w.WriteHeader(200)
	}

	for i, tt := range []struct {
		eventType EventType
		data      any
	}{
		{
			eventType: EventTypeTestPing,
			data:      testPing,
		},
		{
			eventType: EventTypeAccountCreated,
			data:      accountCreated,
		},
		{
			eventType: EventTypeTransferCreated,
			data:      transferCreated,
		},
		{
			eventType: EventTypeAuthorizationExpiring,
			data:      authorizationExpiring,
		},
		{
			eventType: "paymentLink.created",
			data: json.RawMessage(`{
				"code": "HZwnSJDhob",
				"partnerAccountID": "3b5c0f7e-6f0a-4b5e-9d53-0c1d7a0f2f11",
				"merchantAccountID": "a1c6de0b-58f4-4f5e-8a2c-7e1f64f0c922",
				"paymentLinkType": "payment",
				"status": "active"
			}`),
		},
		{
			eventType: "paymentLink.updated",
			data: json.RawMessage(`{
				"code": "HZwnSJDhob",
				"partnerAccountID": "3b5c0f7e-6f0a-4b5e-9d53-0c1d7a0f2f11",
				"merchantAccountID": "a1c6de0b-58f4-4f5e-8a2c-7e1f64f0c922",
				"paymentLinkType": "payment",
				"status": "used",
				"uses": 1,
				"transferID": "f2f0a3de-0a6b-4a0e-8f5b-5f3a3e9c7d33"
			}`),
		},
	} {
		t.Run(fmt.Sprintf("%d %v", i, tt.eventType), func(t *testing.T) {
			dataBytes, err := json.Marshal(tt.data)
			require.NoError(t, err)

			event := Event{
				EventID:   uuid.NewString(),
				EventType: tt.eventType,
				Data:      dataBytes,
				CreatedOn: createdOn,
			}

			var body bytes.Buffer
			err = json.NewEncoder(&body).Encode(event)
			require.NoError(t, err)

			req := httptest.NewRequest(http.MethodPost, "/my-awesome-webhook-url", &body)
			req.Header.Set("x-timestamp", timestamp)
			req.Header.Set("x-nonce", "LwxF1Uk7QOeDq2nzB3theslHbtAo7y3uuncB1PoijwCZZaRZsd8DOtffBT7p")
			req.Header.Set("x-webhook-id", "dff0a709-f982-4475-81e8-214b435c74ab")
			req.Header.Set("x-signature", signature)

			rec := httptest.NewRecorder()
			webhookHandlerFunc(rec, req)
		})
	}
}

func TestBankAccountCreated(t *testing.T) {
	ba := BankAccountCreated{
		BankAccountID: uuid.NewString(),
		AccountID:     uuid.NewString(),
		Status:        moov.BankAccountStatus_New,
	}

	event := Event{
		EventType:          EventTypeBankAccountCreated,
		bankAccountCreated: &ba,
	}

	got, err := event.BankAccountCreated()
	require.NoError(t, err)
	require.Equal(t, ba, *got)
}
