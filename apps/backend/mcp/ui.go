package mcp

import (
	"context"
	"os"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// One self-contained MCP App. Bump the URI on incompatible changes because
// hosts can cache a resource independently of the server and the transcript.
const (
	appURI  = "ui://lazyhundred/workspace-v2.html"
	appMIME = "text/html;profile=mcp-app"
	appFile = "public/build/mcp/app.html"
)

// These tools can open the app. A few additional actions are callable from
// it without inserting another component in the conversation.
var views = map[string]bool{
	"show_overview": true,
	"search_jobs":   true, "get_job": true, "list_saved_jobs": true,
	"rate_job_fit": true, "get_job_fit": true,
	"list_resumes": true, "preview_cv": true, "tailor_cv": true,
	"list_pending_questions": true, "get_application_form": true, "save_answers": true,
	"queue_applications": true, "list_queue": true, "list_applications_needing_answers": true,
	"answer_pending_question": false, "dismiss_pending_question": false, "remove_from_queue": false,
}

func withView(tool *sdk.Tool) *sdk.Tool {
	show, interactive := views[tool.Name]
	// The tools loaded from tools.json are shared by concurrent requests.
	t := *tool
	if !interactive {
		t.Meta = sdk.Meta{"ui": sdk.Meta{"visibility": []string{"model"}}}
		return &t
	}
	ui := sdk.Meta{"visibility": []string{"model", "app"}}
	t.Meta = sdk.Meta{"ui": ui, "openai/widgetAccessible": true}
	if show {
		ui["resourceUri"] = appURI
		t.Meta["openai/outputTemplate"] = appURI
	}
	return &t
}

func addApp(s *sdk.Server) bool {
	// Go-only installations still serve the normal tools. The frontend build
	// runs after Go compilation and ships alongside the server.
	if info, err := os.Stat(appFile); err != nil || info.Size() == 0 {
		return false
	}
	meta := sdk.Meta{"ui": sdk.Meta{
		"domain":        "https://lazyhundred.com",
		"prefersBorder": true,
		"csp":           sdk.Meta{"connectDomains": []string{}, "resourceDomains": []string{}},
	}}
	res := &sdk.Resource{Name: "LazyHundred", URI: appURI, MIMEType: appMIME, Meta: meta}
	s.AddResource(res, func(context.Context, *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		html, err := os.ReadFile(appFile)
		if err != nil {
			return nil, err
		}
		return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{
			{URI: appURI, MIMEType: appMIME, Text: string(html), Meta: meta},
		}}, nil
	})
	return true
}
