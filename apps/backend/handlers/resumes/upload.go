package resumes

import (
	"cmp"
	"encoding/base64"
	"path"
	"strings"

	"go.laravel.com/web"

	"app/agents"
	"app/api"
	"app/mcp"
	"app/models"
	"app/resumes"
)

var uploadSchema = mcp.InputSchema("upload_resume")

// UploadPDF is the JSON upload for MCP. The agent cannot supply extracted
// text, generated content or a file URL. Only the list view goes back.
func UploadPDF(r *web.Request) *web.Response {
	if agent := agents.From(r); agent != nil && !agent.CanUploadResume {
		return web.Fail(api.Fail(api.Forbidden, "Reconnect this app and approve CV uploads to use upload_resume"))
	}
	input, err := r.JSON[map[string]any]()
	if err != nil {
		return web.Fail(err)
	}
	encoded, _ := input["pdfBase64"].(string)
	if len(encoded) > base64.StdEncoding.EncodedLen(resumes.MaxBytes) {
		return web.Fail(api.Fail(api.FileTooLarge, "A CV can be at most 10 MB"))
	}
	if err := uploadSchema.Validate(input); err != nil {
		return web.Fail(api.Invalid("resume", err.Error()))
	}
	pdf, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return web.Fail(api.Invalid("pdfBase64", "Expected the PDF bytes in standard base64"))
	}
	name, _ := input["fileName"].(string)
	name = cmp.Or(name, "resume.pdf")
	label, _ := input["label"].(string)
	label = cmp.Or(strings.TrimSpace(label), strings.TrimSpace(strings.TrimSuffix(name, path.Ext(name))), "CV")
	cv, err := resumes.Upload(r, models.CurrentUser(r).ID, resumes.New{
		Source: "uploaded", FileName: name, Label: label, PDF: pdf,
		StoreOnly: input["addToProfile"] == false, DefaultIfNone: true,
	})
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(cv.Resume).WithStatus(201)
}
