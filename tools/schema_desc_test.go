package tools

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// The jsonschema tag parser splits on commas, so an unescaped comma in a
// description silently truncates the text MCP clients see. Write "\\," instead.
var unescapedComma = regexp.MustCompile(`(^|[^\\]),`)

func TestToolArgDescriptionsEscapeCommas(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	fset := token.NewFileSet()
	for _, f := range files {
		file, err := parser.ParseFile(fset, f, nil, 0)
		require.NoError(t, err)
		ast.Inspect(file, func(n ast.Node) bool {
			field, ok := n.(*ast.Field)
			if !ok || field.Tag == nil {
				return true
			}
			raw, err := strconv.Unquote(field.Tag.Value)
			require.NoError(t, err)
			tag := reflect.StructTag(raw).Get("jsonschema")
			_, desc, found := cutDescription(tag)
			if found && unescapedComma.MatchString(desc) {
				t.Errorf("%s: unescaped comma in description %q", fset.Position(field.Pos()), desc)
			}
			return true
		})
	}
}

func cutDescription(tag string) (string, string, bool) {
	const key = "description="
	for i := 0; i+len(key) <= len(tag); i++ {
		if tag[i:i+len(key)] == key && (i == 0 || tag[i-1] == ',') {
			return tag[:i], tag[i+len(key):], true
		}
	}
	return tag, "", false
}
