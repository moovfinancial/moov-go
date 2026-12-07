package moov_test

import (
	"testing"
	"time"

	"github.com/moovfinancial/moov-go/pkg/moov"
	"github.com/stretchr/testify/require"
)

// Test_ResolutionLinks runs the create, list, get, and delete lifecycle against a shared test merchant.
// While an active link exists, the API rejects another create with 409, so each run must end with no
// active link. A run that stops before the delete step leaves one. The first step deletes those leftovers.
// It skips recent links because the CI matrix jobs run this test at the same time, and a recent link
// can belong to another job that is still running.
func Test_ResolutionLinks(t *testing.T) {
	mc := NewTestClient(t)

	var resolutionLinkCode string

	t.Run("delete leftover active links", func(t *testing.T) {
		links, err := mc.ListResolutionLinks(BgCtx(), MERCHANT_ID)
		NoResponseError(t, err)
		for _, link := range links {
			if link.Status == moov.ResolutionLinkStatus_Active && time.Since(link.CreatedOn) > 10*time.Minute {
				NoResponseError(t, mc.DeleteResolutionLink(BgCtx(), MERCHANT_ID, link.ResolutionLinkCode))
			}
		}
	})

	t.Run("create resolution link", func(t *testing.T) {
		createReq := moov.CreateResolutionLinkRequest{
			Recipient: moov.Recipient{
				Email: "noreply@moov.io",
			},
		}
		created, err := mc.CreateResolutionLink(BgCtx(), MERCHANT_ID, createReq)
		NoResponseError(t, err)
		require.NotNil(t, created)
		require.NotEmpty(t, created.ResolutionLinkCode)
		resolutionLinkCode = created.ResolutionLinkCode
	})

	t.Run("list resolution links", func(t *testing.T) {
		links, err := mc.ListResolutionLinks(BgCtx(), MERCHANT_ID)
		NoResponseError(t, err)
		require.NotEmpty(t, links)
	})

	t.Run("get resolution link", func(t *testing.T) {
		link, err := mc.GetResolutionLink(BgCtx(), MERCHANT_ID, resolutionLinkCode)
		NoResponseError(t, err)
		require.NotNil(t, link)
		require.Equal(t, resolutionLinkCode, link.ResolutionLinkCode)
	})

	t.Run("delete resolution link", func(t *testing.T) {
		err := mc.DeleteResolutionLink(BgCtx(), MERCHANT_ID, resolutionLinkCode)
		NoResponseError(t, err)
	})
}
