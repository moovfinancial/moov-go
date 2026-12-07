package moov

import (
	"context"
	"os"
	"regexp"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/moovfinancial/errors"
	"github.com/moovfinancial/go-agent-pact/pact/valid"
)

const ENV_MOOV_HOST = "MOOV_HOST"
const ENV_MOOV_PUBLIC_KEY = "MOOV_PUBLIC_KEY"
const ENV_MOOV_SECRET_KEY = "MOOV_SECRET_KEY" // #nosec G101

const credentialsValidationChangeID = "moov-go.Credentials.2026-12"

var noWhitespaceRegexp = regexp.MustCompile(`^\S+$`)

func CredentialsDefault() Credentials {
	return Credentials{}
}

func CredentialsFromEnv() Credentials {
	creds := CredentialsDefault()
	creds.PublicKey = os.Getenv(ENV_MOOV_PUBLIC_KEY)
	creds.SecretKey = os.Getenv(ENV_MOOV_SECRET_KEY)

	creds.Host = os.Getenv(ENV_MOOV_HOST)
	if creds.Host == "" {
		creds.Host = "api.moov.io"
	}

	return creds
}

type Credentials struct {
	PublicKey string `yaml:"public_key,omitempty"`
	SecretKey string `yaml:"secret_key,omitempty"`
	Host      string `yaml:"host,omitempty"`
}

func (c Credentials) ValidateWithContext(ctx context.Context) error {
	return valid.ValidateChange(ctx, credentialsValidationChangeID, c,
		func(ctx context.Context) error {
			return validation.ValidateStructWithContext(ctx, &c,
				validation.Field(&c.PublicKey, validation.Required),
				validation.Field(&c.SecretKey, validation.Required),
			)
		},
		func(ctx context.Context) error {
			return validation.ValidateStructWithContext(ctx, &c,
				validation.Field(&c.PublicKey, validation.Required),
				validation.Field(&c.SecretKey, validation.Required),
				validation.Field(&c.Host, validation.Match(noWhitespaceRegexp)),
			)
		},
	)
}

// Deprecated: Use ValidateWithContext instead.
func (c *Credentials) Validate() error {
	err := c.ValidateWithContext(context.Background())
	if err == nil {
		return nil
	}
	if c.PublicKey == "" || c.SecretKey == "" {
		err = errors.Join(ErrCredentialsNotSet, err)
	}
	return errors.Flag(err, errors.NotValid)
}
