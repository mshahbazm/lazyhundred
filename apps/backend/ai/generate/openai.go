package generate

import (
	"context"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
)

// openAI calls OpenAI's Responses API with strict structured output.
//
// Requests are sent with store: false, so OpenAI doesn't store them for
// later retrieval (its abuse-monitoring logs aside, unless the account has
// zero data retention).
type openAI struct{ responses responses.ResponseService }

// newOpenAI uses the SDK's own client, which also reads OPENAI_BASE_URL from
// the process environment: that is how a local stand-in replaces OpenAI.
func newOpenAI(key string) adapter {
	client := openai.NewClient(
		option.WithAPIKey(key),
		option.WithRequestTimeout(requestTimeout),
		option.WithMaxRetries(1),
	)
	return openAI{responses: client.Responses}
}

func (o openAI) send(ctx context.Context, model string, req Request, retry *rejection) (reply, error) {
	params := o.params(model, req)
	if retry != nil {
		// The data first, then the rejected answer and why, as our own
		// message (not inside the data).
		params.Input = responses.ResponseNewParamsInputUnion{OfInputItemList: responses.ResponseInputParam{
			responses.ResponseInputItemParamOfMessage(req.Input, responses.EasyInputMessageRoleUser),
			responses.ResponseInputItemParamOfMessage(retry.answer, responses.EasyInputMessageRoleAssistant),
			responses.ResponseInputItemParamOfMessage(retry.message(), responses.EasyInputMessageRoleDeveloper),
		}}
	}
	resp, err := o.responses.New(ctx, params)
	if err != nil {
		return reply{}, err
	}
	u := resp.Usage
	out := reply{usage: Usage{
		InputTokens:       u.InputTokens,
		CachedInputTokens: u.InputTokensDetails.CachedTokens,
		OutputTokens:      u.OutputTokens,
		ReasoningTokens:   u.OutputTokensDetails.ReasoningTokens,
	}}
	switch {
	// Cut off at the cap, stopped by the content filter, or failed on OpenAI's side.
	case resp.Status == responses.ResponseStatusIncomplete && resp.IncompleteDetails.Reason == "content_filter":
		out.failure = ReasonFiltered
	case resp.Status == responses.ResponseStatusIncomplete:
		out.failure = ReasonCutOff
	case resp.Status != responses.ResponseStatusCompleted:
		out.failure = ReasonResponseFailed
	case refusedResponse(resp):
		out.failure = ReasonRefused
	default:
		out.text = resp.OutputText()
	}
	return out, nil
}

func (o openAI) body(model string, req Request) any { return o.params(model, req) }

func (openAI) params(model string, req Request) responses.ResponseNewParams {
	params := responses.ResponseNewParams{
		Model:        model,
		Instructions: openai.String(req.Prompt.Instructions),
		Input:        responses.ResponseNewParamsInputUnion{OfString: openai.String(req.Input)},
		Text: responses.ResponseTextConfigParam{
			Format: responses.ResponseFormatTextConfigUnionParam{
				OfJSONSchema: &responses.ResponseFormatTextJSONSchemaConfigParam{
					Name:   string(req.Prompt.Purpose),
					Schema: req.Output.JSON(),
					Strict: openai.Bool(true),
				},
			},
		},
		MaxOutputTokens: openai.Int(req.MaxOutputTokens),
		Store:           openai.Bool(false),
	}
	if req.Effort != "" {
		params.Reasoning = shared.ReasoningParam{Effort: shared.ReasoningEffort(req.Effort)}
	}
	return params
}

// refusedResponse is whether the model declined to answer.
func refusedResponse(r *responses.Response) bool {
	for _, item := range r.Output {
		if item.Type != "message" {
			continue
		}
		for _, part := range item.Content {
			if part.Type == "refusal" {
				return true
			}
		}
	}
	return false
}
