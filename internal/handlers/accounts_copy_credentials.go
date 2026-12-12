package handlers

import (
	"github.com/google/uuid"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

// applyCopiedCredentials fills the empty credential fields of a create
// request (access token, app secret, app ID, API version) from another
// WhatsApp account of the same organisation, named by
// req.CopyCredentialsFrom. Secrets are copied server-side, so a caller that
// can never read a stored token (the browser, the MCP connector) can still
// add a second number under the same Meta system user and app.
//
// Values the caller sent explicitly always win. Returns errEnvelopeSent after
// answering with an error envelope.
func (a *App) applyCopiedCredentials(r *fastglue.Request, orgID uuid.UUID, req *AccountRequest) error {
	if req.CopyCredentialsFrom == "" {
		return nil
	}
	sourceID, err := uuid.Parse(req.CopyCredentialsFrom)
	if err != nil {
		_ = r.SendErrorEnvelope(fasthttp.StatusBadRequest, "copy_credentials_from must be an account ID", nil, "")
		return errEnvelopeSent
	}

	var source models.WhatsAppAccount
	if err := a.DB.Where("id = ? AND organization_id = ?", sourceID, orgID).First(&source).Error; err != nil {
		_ = r.SendErrorEnvelope(fasthttp.StatusNotFound, "Account to copy credentials from not found", nil, "")
		return errEnvelopeSent
	}
	a.decryptAccountSecrets(&source)

	if req.AccessToken == "" {
		req.AccessToken = source.AccessToken
	}
	if req.AppSecret == "" {
		req.AppSecret = source.AppSecret
	}
	if req.AppID == "" {
		req.AppID = source.AppID
	}
	if req.APIVersion == "" {
		req.APIVersion = source.APIVersion
	}
	return nil
}
