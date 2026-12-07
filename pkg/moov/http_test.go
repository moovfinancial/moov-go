package moov

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/moovfinancial/errors"
	"github.com/moovfinancial/go-agent-pact/pact/valid"
	"github.com/stretchr/testify/require"
)

func TestDefaultHttpClient_HasTimeout(t *testing.T) {
	c := DefaultHttpClient()
	require.Equal(t, DefaultHTTPTimeout, c.Timeout)
	require.Greater(t, c.Timeout, time.Duration(0))
	require.Less(t, c.Timeout, 2*time.Minute)
}

func TestCallHttp_ClientTimeout(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)

	c, err := NewClient(WithCredentials(Credentials{PublicKey: "pk", SecretKey: "sk"}))
	require.NoError(t, err)
	c.Credentials.Host = strings.TrimPrefix(srv.URL, "http://")
	c.moovURLScheme = "http"
	c.HttpClient = &http.Client{Timeout: 100 * time.Millisecond}

	start := time.Now()
	_, err = c.CallHttp(context.Background(), Endpoint(http.MethodGet, "/ping"))
	elapsed := time.Since(start)

	<-started
	require.Error(t, err)
	require.Less(t, elapsed, time.Second, "request hung %s, expected client timeout", elapsed)
}

func TestHTTPCallResponse(t *testing.T) {
	t.Run("400", func(t *testing.T) {
		resp := &httpCallResponse{
			resp: &http.Response{
				StatusCode: http.StatusBadRequest,
			},
			body: []byte(`{"error":"X-Idempotency-Key HTTP header must be a valid UUID"}`),
		}
		expected := strings.TrimSpace(`
error from moov - status: bad_request http.request_id:  http.status_code: 400
  X-Idempotency-Key HTTP header must be a valid UUID
`)
		require.Equal(t, expected, resp.Error())
	})

	t.Run("409 and 422", func(t *testing.T) {
		resp := &httpCallResponse{
			resp: &http.Response{
				StatusCode: http.StatusUnprocessableEntity,
			},
			body: []byte(`{"profile":{"business":{"taxID":{"ein":{"number":"must be a valid employer identification number"}}}}}`),
		}
		expected := "error from moov - status: failed_validation http.request_id:  http.status_code: 422 - profile.business.taxID.ein.number: must be a valid employer identification number"
		require.Equal(t, expected, resp.Error())
	})
}

func TestCallHttp_AuthHeader(t *testing.T) {
	type capture struct {
		auth     string
		allAuths []string
		origin   string
		referer  string
	}

	newClient := func(t *testing.T, cfg ...ClientConfigurable) (*Client, *capture) {
		t.Helper()
		cap := &capture{}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cap.auth = r.Header.Get("Authorization")
			cap.allAuths = r.Header.Values("Authorization")
			cap.origin = r.Header.Get("Origin")
			cap.referer = r.Header.Get("Referer")
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(srv.Close)

		host := strings.TrimPrefix(srv.URL, "http://")
		// Stub credentials up front so the tests don't depend on MOOV_* env vars.
		cfg = append([]ClientConfigurable{WithCredentials(Credentials{PublicKey: "pk", SecretKey: "sk"})}, cfg...)
		cfg = append(cfg, WithMoovURLScheme("http"))

		c, err := NewClient(cfg...)
		require.NoError(t, err)
		c.Credentials.Host = host
		return c, cap
	}

	t.Run("Credentials.Token sends Bearer and omits Basic", func(t *testing.T) {
		c, cap := newClient(t)
		c = c.WithBearerToken("abc")
		_, err := c.CallHttp(context.Background(), Endpoint(http.MethodGet, "/ping"))
		require.NoError(t, err)
		require.Equal(t, "Bearer abc", cap.auth)
		require.Empty(t, cap.origin)
		require.Empty(t, cap.referer)
	})

	t.Run("WithToken option sets the bearer", func(t *testing.T) {
		c, cap := newClient(t)
		c = c.WithBearerToken("xyz")
		_, err := c.CallHttp(context.Background(), Endpoint(http.MethodGet, "/ping"))
		require.NoError(t, err)
		require.Equal(t, "Bearer xyz", cap.auth)
	})

	t.Run("WithOrigin and WithReferer set their headers", func(t *testing.T) {
		c, cap := newClient(t)
		c = c.WithBearerToken("abc", WithOrigin("https://example.com"), WithReferer("https://example.com/checkout"))
		_, err := c.CallHttp(context.Background(), Endpoint(http.MethodGet, "/ping"))
		require.NoError(t, err)
		require.Equal(t, "Bearer abc", cap.auth)
		require.Equal(t, "https://example.com", cap.origin)
		require.Equal(t, "https://example.com/checkout", cap.referer)
	})

	t.Run("origin and referer carry over to a re-tokened client", func(t *testing.T) {
		c, cap := newClient(t)
		c = c.WithBearerToken("abc", WithOrigin("https://example.com")).WithBearerToken("def")
		_, err := c.CallHttp(context.Background(), Endpoint(http.MethodGet, "/ping"))
		require.NoError(t, err)
		require.Equal(t, "Bearer def", cap.auth)
		require.Equal(t, "https://example.com", cap.origin)
	})

	t.Run("falls back to Basic auth when no token is set", func(t *testing.T) {
		c, cap := newClient(t, WithCredentials(Credentials{PublicKey: "pk", SecretKey: "sk"}))
		_, err := c.CallHttp(context.Background(), Endpoint(http.MethodGet, "/ping"))
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(cap.auth, "Basic "), "expected Basic auth, got %q", cap.auth)
	})

	t.Run("Basic auth does not send origin or referer", func(t *testing.T) {
		c, cap := newClient(t)
		c.origin, c.referer = "https://example.com", "https://example.com/checkout"
		_, err := c.CallHttp(context.Background(), Endpoint(http.MethodGet, "/ping"))
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(cap.auth, "Basic "), "expected Basic auth, got %q", cap.auth)
		require.Empty(t, cap.origin)
		require.Empty(t, cap.referer)
	})

	t.Run("only one Authorization header is sent", func(t *testing.T) {
		c, cap := newClient(t)
		c = c.WithBearerToken("abc")
		_, err := c.CallHttp(context.Background(), Endpoint(http.MethodGet, "/ping"),
			Header("Authorization", "Bearer caller-supplied"))
		require.NoError(t, err)
		require.Len(t, cap.allAuths, 1)
		require.Equal(t, "Bearer abc", cap.auth)
	})
}

func TestCredentials_Validate(t *testing.T) {
	t.Run("public+secret is valid", func(t *testing.T) {
		c := Credentials{PublicKey: "pk", SecretKey: "sk"}
		require.NoError(t, c.Validate())
		require.NoError(t, c.ValidateWithContext(t.Context()))
	})

	t.Run("empty is invalid", func(t *testing.T) {
		c := Credentials{}

		err := c.Validate()
		require.ErrorIs(t, err, ErrCredentialsNotSet)
		require.True(t, errors.HasFlag(err, errors.NotValid))
		var wrapFields validation.Errors
		require.ErrorAs(t, err, &wrapFields)
		require.Contains(t, wrapFields, "PublicKey")
		require.Contains(t, wrapFields, "SecretKey")

		ctxErr := c.ValidateWithContext(t.Context())
		require.False(t, errors.HasFlag(ctxErr, errors.NotValid))
		var ctxFields validation.Errors
		require.ErrorAs(t, ctxErr, &ctxFields)
		require.Contains(t, ctxFields, "PublicKey")
		require.Contains(t, ctxFields, "SecretKey")
	})

	t.Run("partial basic creds is invalid", func(t *testing.T) {
		missingSecret := &Credentials{PublicKey: "pk"}
		err := missingSecret.Validate()
		require.ErrorIs(t, err, ErrCredentialsNotSet)
		require.True(t, errors.HasFlag(err, errors.NotValid))
		var missingSecretFields validation.Errors
		require.ErrorAs(t, missingSecret.ValidateWithContext(t.Context()), &missingSecretFields)
		require.Contains(t, missingSecretFields, "SecretKey")
		require.NotContains(t, missingSecretFields, "PublicKey")

		missingPublic := &Credentials{SecretKey: "sk"}
		err = missingPublic.Validate()
		require.ErrorIs(t, err, ErrCredentialsNotSet)
		require.True(t, errors.HasFlag(err, errors.NotValid))
		var missingPublicFields validation.Errors
		require.ErrorAs(t, missingPublic.ValidateWithContext(t.Context()), &missingPublicFields)
		require.Contains(t, missingPublicFields, "PublicKey")
		require.NotContains(t, missingPublicFields, "SecretKey")
	})

	t.Run("host whitespace runs in shadow by default", func(t *testing.T) {
		c := Credentials{PublicKey: "pk", SecretKey: "sk", Host: "api moov.io"}
		require.NoError(t, c.ValidateWithContext(t.Context()))
		require.NoError(t, c.Validate())
	})

	t.Run("host whitespace rejected when change enforced", func(t *testing.T) {
		valid.Configure(valid.Config{Enforce: []string{credentialsValidationChangeID}})
		t.Cleanup(func() { valid.Configure(valid.Config{}) })

		require.NoError(t, Credentials{PublicKey: "pk", SecretKey: "sk"}.ValidateWithContext(t.Context()))
		require.NoError(t, Credentials{PublicKey: "pk", SecretKey: "sk", Host: "api.moov.io"}.ValidateWithContext(t.Context()))

		c := Credentials{PublicKey: "pk", SecretKey: "sk", Host: "api moov.io"}
		ctxErr := c.ValidateWithContext(t.Context())
		require.False(t, errors.HasFlag(ctxErr, errors.NotValid))
		var ctxFields validation.Errors
		require.ErrorAs(t, ctxErr, &ctxFields)
		require.Contains(t, ctxFields, "Host")

		err := c.Validate()
		require.True(t, errors.HasFlag(err, errors.NotValid))
		require.NotErrorIs(t, err, ErrCredentialsNotSet)
		var wrapFields validation.Errors
		require.ErrorAs(t, err, &wrapFields)
		require.Contains(t, wrapFields, "Host")
	})
}
