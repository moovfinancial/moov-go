package moov_test

import (
	"os"
	"runtime"
	"testing"

	"github.com/moovfinancial/moov-go/pkg/moov"
	"github.com/stretchr/testify/require"
)

func Test_ResolutionLinks(t *testing.T) {
	// The CI matrix runs every OS at the same time against one shared merchant. Concurrent runs would
	// create conflicting links and delete each other's links, so only the Linux job runs this test.
	if os.Getenv("CI") != "" && runtime.GOOS != "linux" {
		t.Skip("runs only in the Linux CI job because the test merchant's link state is shared")
	}

	mc := NewTestClient(t)

	var resolutionLinkCode string

	// A run that stops before "delete resolution link" leaves an active link, and the API rejects
	// every later create with 409 until that link is gone.
	t.Run("delete leftover active links", func(t *testing.T) {
		links, err := mc.ListResolutionLinks(BgCtx(), MERCHANT_ID)
		NoResponseError(t, err)
		for _, link := range links {
			if link.Status == moov.ResolutionLinkStatus_Active {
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
