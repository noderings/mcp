package backend

import (
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

func errNotFound(resource string) error {
	return toolerr.New(toolerr.CodeNotFound, resource+" not found", "")
}

func errInvalid(message, hint string) error {
	return toolerr.New(toolerr.CodeInvalid, message, hint)
}
