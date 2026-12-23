// Package noderingsmcp provides Grafana-style MustTool / ConvertTool helpers for mcp-go.
package noderingsmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/invopop/jsonschema"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

// Tool is a tool definition plus its handler.
type Tool struct {
	Tool    mcp.Tool
	Handler server.ToolHandlerFunc
}

// Register adds the tool to an MCP server.
func (t Tool) Register(s *server.MCPServer) {
	s.AddTool(t.Tool, t.Handler)
}

// listEnvelope is the success object for slice results. MCP outputSchema must be type "object".
type listEnvelope struct {
	Items any `json:"items"`
}

// MustTool creates a Tool or panics (for package-level registration).
func MustTool[T any, R any](
	name, description string,
	toolHandler func(ctx context.Context, request T) (R, error),
	options []mcp.ToolOption,
) Tool {
	tool, handler, err := ConvertTool(name, description, toolHandler, options...)
	if err != nil {
		panic(err)
	}
	return Tool{Tool: tool, Handler: handler}
}

// ConvertTool reflects a typed handler into an mcp.Tool with JSON Schema input and output.
func ConvertTool[T any, R any](
	name, description string,
	toolHandler func(ctx context.Context, request T) (R, error),
	options ...mcp.ToolOption,
) (mcp.Tool, server.ToolHandlerFunc, error) {
	zero := mcp.Tool{}
	handlerValue := reflect.ValueOf(toolHandler)
	handlerType := handlerValue.Type()
	if handlerType.Kind() != reflect.Func {
		return zero, nil, errors.New("tool handler must be a function")
	}
	if handlerType.NumIn() != 2 {
		return zero, nil, errors.New("tool handler must have 2 arguments")
	}
	if handlerType.NumOut() != 2 {
		return zero, nil, errors.New("tool handler must return 2 values")
	}
	if handlerType.In(0) != reflect.TypeOf((*context.Context)(nil)).Elem() {
		return zero, nil, errors.New("tool handler first argument must be context.Context")
	}
	if handlerType.Out(1).Kind() != reflect.Interface {
		return zero, nil, errors.New("tool handler second return value must be error")
	}
	argType := handlerType.In(1)
	if argType.Kind() != reflect.Struct {
		return zero, nil, errors.New("tool handler second argument must be a struct")
	}

	inputSchema, err := schemaObjectFromType(argType)
	if err != nil {
		return zero, nil, fmt.Errorf("input schema: %w", err)
	}
	schemaBytes, err := json.Marshal(inputSchema)
	if err != nil {
		return zero, nil, fmt.Errorf("marshal input schema: %w", err)
	}

	outType := handlerType.Out(0)
	outputSchema, wrapList, err := outputSchemaFor(outType)
	if err != nil {
		return zero, nil, err
	}

	handler := func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if _, err := auth.FromContext(ctx); err != nil {
			return toolerr.Result(toolerr.New(toolerr.CodeUnauthenticated, "authentication required", "")), nil //nolint:nilerr // the failure goes back to the client as a tool result, not as a Go error
		}
		argBytes, err := json.Marshal(request.Params.Arguments)
		if err != nil {
			return toolerr.Result(toolerr.New(toolerr.CodeInvalid, "invalid arguments", "")), nil //nolint:nilerr // the failure goes back to the client as a tool result, not as a Go error
		}
		if len(argBytes) == 0 || string(argBytes) == "null" {
			argBytes = []byte("{}")
		}

		unmarshaledArgs := reflect.New(argType).Interface()
		dec := json.NewDecoder(bytes.NewReader(argBytes))
		dec.DisallowUnknownFields()
		if err := dec.Decode(unmarshaledArgs); err != nil {
			return toolerr.Result(toolerr.New(toolerr.CodeInvalid, "invalid arguments", "check JSON types, required fields, and extra keys")), nil //nolint:nilerr // the failure goes back to the client as a tool result, not as a Go error
		}

		of := reflect.ValueOf(unmarshaledArgs)
		args := []reflect.Value{reflect.ValueOf(ctx), of.Elem()}
		output := handlerValue.Call(args)

		var handlerErr error
		if output[1].Kind() == reflect.Interface && !output[1].IsNil() {
			var ok bool
			handlerErr, ok = output[1].Interface().(error)
			if !ok {
				return nil, errors.New("tool handler second return value must be error")
			}
		}
		if handlerErr != nil {
			return toolerr.Result(handlerErr), nil
		}

		if callResult, ok := asCallToolResult(output[0]); ok {
			return callResult, nil
		}

		return mcp.NewToolResultStructuredOnly(normalizeResult(output[0], wrapList, outType)), nil
	}

	t := mcp.Tool{
		Name:           name,
		Description:    description,
		RawInputSchema: schemaBytes,
	}
	if outputSchema.Type != "" {
		t.OutputSchema = outputSchema
	}
	for _, option := range options {
		option(&t)
	}
	return t, handler, nil
}

func asCallToolResult(v reflect.Value) (*mcp.CallToolResult, bool) {
	if !v.IsValid() {
		return nil, false
	}
	if v.Kind() == reflect.Interface && !v.IsNil() {
		v = v.Elem()
	}
	if !v.IsValid() || (v.Kind() == reflect.Pointer && v.IsNil()) {
		return nil, false
	}
	res, ok := v.Interface().(*mcp.CallToolResult)
	return res, ok
}

func normalizeResult(v reflect.Value, wrapList bool, outType reflect.Type) any {
	if wrapList {
		var items any
		if !v.IsValid() || v.IsNil() {
			items = reflect.MakeSlice(outType, 0, 0).Interface()
		} else {
			items = v.Interface()
			rv := reflect.ValueOf(items)
			if rv.Kind() == reflect.Slice && rv.IsNil() {
				items = reflect.MakeSlice(outType, 0, 0).Interface()
			}
		}
		return listEnvelope{Items: items}
	}

	if !v.IsValid() || ((v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface || v.Kind() == reflect.Map) && v.IsNil()) {
		if outType.Kind() == reflect.Pointer {
			return reflect.New(outType.Elem()).Elem().Interface()
		}
		return map[string]any{}
	}
	if v.Kind() == reflect.Pointer {
		return v.Elem().Interface()
	}
	return v.Interface()
}

func outputSchemaFor(outType reflect.Type) (mcp.ToolOutputSchema, bool, error) {
	if outType == reflect.TypeOf((*mcp.CallToolResult)(nil)) {
		return mcp.ToolOutputSchema{}, false, nil
	}
	if outType.Kind() == reflect.Interface && outType.NumMethod() == 0 {
		return mcp.ToolOutputSchema{}, false, errors.New("tool handler result must be a concrete type, not any")
	}

	if outType.Kind() == reflect.Slice {
		elemSchema := jsonSchemaReflector.ReflectFromType(outType.Elem())
		return mcp.ToolOutputSchema{
			Type: "object",
			Properties: map[string]any{
				"items": map[string]any{
					"type":        "array",
					"description": "Matching resources; empty if none",
					"items":       elemSchema,
				},
			},
			Required:             []string{"items"},
			AdditionalProperties: false,
		}, true, nil
	}

	schemaType := outType
	if outType.Kind() == reflect.Pointer {
		schemaType = outType.Elem()
	}
	if schemaType.Kind() != reflect.Struct {
		return mcp.ToolOutputSchema{}, false, fmt.Errorf("tool handler result must be a struct, pointer to struct, or slice, got %s", outType)
	}
	obj, err := schemaObjectFromType(schemaType)
	if err != nil {
		return mcp.ToolOutputSchema{}, false, err
	}
	obj.Type = "object"
	return mcp.ToolOutputSchema(obj), false, nil
}

func schemaObjectFromType(t reflect.Type) (mcp.ToolArgumentsSchema, error) {
	if t.Kind() == reflect.Struct && t.NumField() == 0 {
		return mcp.ToolArgumentsSchema{
			Type:                 "object",
			Properties:           map[string]any{},
			Required:             []string{},
			AdditionalProperties: false,
		}, nil
	}
	jsonSchema := jsonSchemaReflector.ReflectFromType(t)
	properties := map[string]any{}
	if jsonSchema.Properties != nil {
		properties = make(map[string]any, jsonSchema.Properties.Len())
		for pair := jsonSchema.Properties.Oldest(); pair != nil; pair = pair.Next() {
			properties[pair.Key] = pair.Value
		}
	}
	schemaType := "object"
	if jsonSchema.Type != "" {
		schemaType = jsonSchema.Type
	}
	return mcp.ToolArgumentsSchema{
		Type:                 schemaType,
		Properties:           properties,
		Required:             jsonSchema.Required,
		AdditionalProperties: false,
	}, nil
}

var jsonSchemaReflector = jsonschema.Reflector{
	Anonymous:                  true,
	RequiredFromJSONSchemaTags: true,
	DoNotReference:             true,
	ExpandedStruct:             true,
	AllowAdditionalProperties:  false,
}
