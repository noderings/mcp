package noderingsmcp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

func testToolCtx() context.Context {
	return auth.WithIdentity(context.Background(), auth.Identity{Subject: "test", Source: "stdio"})
}

type testArgs struct {
	ID string `json:"id" jsonschema:"required,description=Resource UUID"`
}

type testOut struct {
	Name string `json:"name"`
}

func TestConvertToolSuccessAndErrorPayloads(t *testing.T) {
	tool, handler, err := ConvertTool("get_thing", "Get a thing.",
		func(_ context.Context, args testArgs) (*testOut, error) {
			if args.ID == "bad" {
				return nil, toolerr.New(toolerr.CodeInvalid, "id must be a UUID", "use a canonical UUID string")
			}
			return &testOut{Name: "ok"}, nil
		},
	)
	require.NoError(t, err)

	raw, err := json.Marshal(tool)
	require.NoError(t, err)
	var listed map[string]any
	require.NoError(t, json.Unmarshal(raw, &listed))
	inSchema, ok := listed["inputSchema"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "object", inSchema["type"])
	inProps, ok := inSchema["properties"].(map[string]any)
	require.True(t, ok)
	require.Contains(t, inProps, "id")

	outSchema, ok := listed["outputSchema"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "object", outSchema["type"])
	outProps, ok := outSchema["properties"].(map[string]any)
	require.True(t, ok)
	require.Contains(t, outProps, "name")

	ctx := testToolCtx()
	success, err := handler(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "get_thing", Arguments: map[string]any{"id": "abc"}},
	})
	require.NoError(t, err)
	require.False(t, success.IsError)
	require.NotNil(t, success.StructuredContent)
	got, ok := success.StructuredContent.(testOut)
	require.True(t, ok)
	require.Equal(t, "ok", got.Name)
	text := mcp.GetTextFromContent(success.Content[0])
	require.JSONEq(t, `{"name":"ok"}`, text)

	fail, err := handler(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "get_thing", Arguments: map[string]any{"id": "bad"}},
	})
	require.NoError(t, err)
	require.True(t, fail.IsError)
	var te toolerr.Error
	require.NoError(t, json.Unmarshal([]byte(mcp.GetTextFromContent(fail.Content[0])), &te))
	require.Equal(t, toolerr.CodeInvalid, te.Code)
	require.NotContains(t, te.Message, "stack")
}

func TestConvertToolEmptyListEnvelope(t *testing.T) {
	tool, handler, err := ConvertTool("list_things", "List things.",
		func(context.Context, struct{}) ([]testOut, error) {
			return nil, nil
		},
	)
	require.NoError(t, err)
	require.Equal(t, "object", tool.OutputSchema.Type)
	require.Contains(t, tool.OutputSchema.Properties, "items")

	res, err := handler(testToolCtx(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "list_things"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)
	text := mcp.GetTextFromContent(res.Content[0])
	require.JSONEq(t, `{"items":[]}`, text)

	env, ok := res.StructuredContent.(listEnvelope)
	require.True(t, ok)
	b, err := json.Marshal(env.Items)
	require.NoError(t, err)
	require.JSONEq(t, `[]`, string(b))
}

func TestConvertToolRejectsUnknownFields(t *testing.T) {
	_, handler, err := ConvertTool("get_thing", "Get a thing.",
		func(context.Context, testArgs) (*testOut, error) {
			t.Fatal("handler must not run with extra fields")
			return &testOut{}, nil
		},
	)
	require.NoError(t, err)

	res, err := handler(testToolCtx(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "get_thing",
			Arguments: map[string]any{"id": "abc", "password": "secret"},
		},
	})
	require.NoError(t, err)
	require.True(t, res.IsError)
	var te toolerr.Error
	require.NoError(t, json.Unmarshal([]byte(mcp.GetTextFromContent(res.Content[0])), &te))
	require.Equal(t, toolerr.CodeInvalid, te.Code)
	require.NotContains(t, te.Message, "secret")
	require.NotContains(t, te.Hint, "secret")
}

func TestConvertToolRequiresIdentity(t *testing.T) {
	_, handler, err := ConvertTool("get_thing", "Get a thing.",
		func(context.Context, testArgs) (*testOut, error) {
			t.Fatal("handler must not run without identity")
			return &testOut{}, nil
		},
	)
	require.NoError(t, err)

	res, err := handler(context.Background(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "get_thing", Arguments: map[string]any{"id": "abc"}},
	})
	require.NoError(t, err)
	require.True(t, res.IsError)
	var te toolerr.Error
	require.NoError(t, json.Unmarshal([]byte(mcp.GetTextFromContent(res.Content[0])), &te))
	require.Equal(t, toolerr.CodeUnauthenticated, te.Code)
}

func TestConvertToolRejectsAnyResult(t *testing.T) {
	_, _, err := ConvertTool("bad", "bad",
		func(context.Context, struct{}) (any, error) {
			return nil, nil
		},
	)
	require.Error(t, err)
	require.Contains(t, err.Error(), "concrete type")
}
