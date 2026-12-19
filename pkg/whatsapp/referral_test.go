package whatsapp_test

import (
	"encoding/json"
	"testing"

	"github.com/shridarpatil/whatomate/pkg/whatsapp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A referral field in a shape we don't expect must not fail the decode of
// the webhook that carries it. The field is dropped and the rest is kept.
func TestReferral_UnmarshalJSON_IgnoresUnexpectedShapes(t *testing.T) {
	t.Parallel()

	var msg struct {
		ID       string             `json:"id"`
		Referral *whatsapp.Referral `json:"referral"`
	}
	err := json.Unmarshal([]byte(`{
		"id": "wamid.1",
		"referral": {
			"source_id": 120226305854810726,
			"source_type": "ad",
			"welcome_message": "Hi there!",
			"ctwa_clid": "clid-1"
		}
	}`), &msg)
	require.NoError(t, err)
	assert.Equal(t, "wamid.1", msg.ID)
	require.NotNil(t, msg.Referral)
	assert.Equal(t, "ad", msg.Referral.SourceType)
	assert.Equal(t, "clid-1", msg.Referral.CtwaClid)
	assert.Empty(t, msg.Referral.SourceID)
	assert.Nil(t, msg.Referral.WelcomeMessage)
}

func TestReferral_UnmarshalJSON_NotAnObject(t *testing.T) {
	t.Parallel()

	var msg struct {
		Referral *whatsapp.Referral `json:"referral"`
	}
	require.NoError(t, json.Unmarshal([]byte(`{"referral": "ad"}`), &msg))
	require.NotNil(t, msg.Referral)
	assert.Equal(t, whatsapp.Referral{}, *msg.Referral)
}

// Postgres jsonb can't store NUL, so it is removed when decoding.
func TestReferral_UnmarshalJSON_StripsNUL(t *testing.T) {
	t.Parallel()

	var r whatsapp.Referral
	require.NoError(t, json.Unmarshal([]byte(`{"body": "a\u0000b", "welcome_message": {"text": "c\u0000d"}}`), &r))
	assert.Equal(t, "ab", r.Body)
	require.NotNil(t, r.WelcomeMessage)
	assert.Equal(t, "cd", r.WelcomeMessage.Text)
}

func TestReferral_UnmarshalJSON_Full(t *testing.T) {
	t.Parallel()

	var r whatsapp.Referral
	require.NoError(t, json.Unmarshal([]byte(`{
		"source_url": "https://fb.me/3cr4Wqqkv",
		"source_id": "120226305854810726",
		"source_type": "ad",
		"headline": "Chat with us",
		"body": "Summer Succulents are here!",
		"media_type": "video",
		"image_url": "https://img",
		"video_url": "https://vid",
		"thumbnail_url": "https://thumb",
		"ctwa_clid": "clid-1",
		"welcome_message": {"text": "Hi there!"},
		"ref": "seq-1"
	}`), &r))
	assert.Equal(t, whatsapp.Referral{
		SourceURL:      "https://fb.me/3cr4Wqqkv",
		SourceID:       "120226305854810726",
		SourceType:     "ad",
		Headline:       "Chat with us",
		Body:           "Summer Succulents are here!",
		MediaType:      "video",
		ImageURL:       "https://img",
		VideoURL:       "https://vid",
		ThumbnailURL:   "https://thumb",
		CtwaClid:       "clid-1",
		WelcomeMessage: &whatsapp.ReferralWelcomeMessage{Text: "Hi there!"},
		Ref:            "seq-1",
	}, r)
}
