package jsonschema

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/invopop/jsonschema/examples"
)

func TestCommentsSchemaGeneration(t *testing.T) {
	tests := []struct {
		typ       any
		reflector *Reflector
		fixture   string
	}{
		{&examples.User{}, prepareCommentReflector(t), "fixtures/go_comments.json"},
		{&examples.User{}, prepareCommentReflector(t, WithFullComment()), "fixtures/go_comments_full.json"},
		{&examples.User{}, prepareCustomCommentReflector(t), "fixtures/custom_comments.json"},
	}
	for _, tt := range tests {
		name := strings.TrimSuffix(filepath.Base(tt.fixture), ".json")
		t.Run(name, func(t *testing.T) {
			compareSchemaOutput(t,
				tt.fixture, tt.reflector, tt.typ,
			)
		})
	}
}

func prepareCommentReflector(t *testing.T, opts ...CommentOption) *Reflector {
	t.Helper()
	r := new(Reflector)
	err := r.AddGoComments("github.com/invopop/jsonschema", "./examples", opts...)
	require.NoError(t, err, "did not expect error while adding comments")
	return r
}

func TestAddGoCommentsSkipsUnexportedTypes(t *testing.T) {
	dir := t.TempDir()
	src := `package sample

// exportedDoc documents the Exported type.
type Exported struct {
	// Field is a field comment.
	Field string
}

// unexportedDoc documents the unexported type.
type unexported struct {
	Field string
}
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sample.go"), []byte(src), 0o600))

	r := new(Reflector)
	require.NoError(t, r.AddGoComments("example.com/sample", dir))

	var exportedFound bool
	for k := range r.CommentMap {
		require.NotContains(t, k, "unexported", "unexported type must not appear in comment map")
		if strings.HasSuffix(k, ".Exported") {
			exportedFound = true
		}
	}
	require.True(t, exportedFound, "exported type should have been picked up")
}

func prepareCustomCommentReflector(t *testing.T) *Reflector {
	t.Helper()
	r := new(Reflector)
	r.LookupComment = func(t reflect.Type, f string) string {
		if t != reflect.TypeOf(examples.User{}) {
			// To test the interaction between a custom LookupComment function and the
			// AddGoComments function, we only override comments for the User type.
			return ""
		}
		if f == "" {
			return fmt.Sprintf("Go type %s, defined in package %s.", t.Name(), t.PkgPath())
		}
		return fmt.Sprintf("Field %s of Go type %s.%s.", f, t.PkgPath(), t.Name())
	}
	// Also add the Go comments.
	err := r.AddGoComments("github.com/invopop/jsonschema", "./examples")
	require.NoError(t, err, "did not expect error while adding comments")
	return r
}

func TestRewriteCommentFieldNames(t *testing.T) {
	type Config struct {
		PortNumber int    `json:"port" yaml:"socket-port"`
		Display    string `json:"label" jsonschema_description:"Display has a manual description."`
		HostName   string `json:"host"`
	}
	typ := reflect.TypeOf(Config{})
	prefix := fullyQualifiedTypeName(typ)
	r := &Reflector{
		ExpandedStruct: true,
		KeyNamer:       strings.ToUpper,
		CommentMap: map[string]string{
			prefix:                 "Config holds the settings.",
			prefix + ".PortNumber": "The PortNumber identifies the socket.\nKeep PortNumber here.",
			prefix + ".Display":    "Display has a Go comment.",
		},
		LookupComment: func(t reflect.Type, field string) string {
			if t == typ && field == "HostName" {
				return "A HostName identifies the server."
			}
			return ""
		},
	}

	schema := r.Reflect(Config{})
	untouched, ok := schema.Properties.Get("PORT")
	require.True(t, ok)
	require.Equal(t, r.CommentMap[prefix+".PortNumber"], untouched.Description)

	r.RewriteCommentFieldNames = true
	for _, tc := range []struct{ tag, property string }{
		{"", "PORT"},
		{"yaml", "SOCKET-PORT"},
	} {
		r.FieldNameTag = tc.tag
		schema = r.Reflect(Config{})
		port, ok := schema.Properties.Get(tc.property)
		require.True(t, ok)
		require.Equal(t, "The "+tc.property+" identifies the socket.\nKeep PortNumber here.", port.Description)
		require.Equal(t, "Config holds the settings.", schema.Description)
	}
	schema = r.Reflect(Config{})
	host, ok := schema.Properties.Get("HOSTNAME")
	require.True(t, ok)
	require.Equal(t, "A HOSTNAME identifies the server.", host.Description)
	manual, ok := schema.Properties.Get("DISPLAY")
	require.True(t, ok)
	require.Equal(t, "Display has a manual description.", manual.Description)
	require.Equal(t, "The PortNumber identifies the socket.\nKeep PortNumber here.", r.CommentMap[prefix+".PortNumber"])
}

func TestRewriteFieldCommentMatchesWholeWord(t *testing.T) {
	for _, tc := range []struct{ comment, want string }{
		{"ID", "id"},
		{"An\tID is required.", "An\tid is required."},
		{"The  ID is required.", "The  id is required."},
		{"Identifier starts here.", "Identifier starts here."},
		{"Use ID here.", "Use ID here."},
		{"", ""},
	} {
		t.Run(tc.comment, func(t *testing.T) {
			require.Equal(t, tc.want, rewriteFieldComment(tc.comment, "ID", "id"))
		})
	}
}

func TestRewriteExtractedGoComment(t *testing.T) {
	r := prepareCommentReflector(t)
	r.RewriteCommentFieldNames = true
	schema := r.Reflect(examples.User{})
	pet := schema.Definitions["Pet"]
	require.NotNil(t, pet)
	name, ok := pet.Properties.Get("name")
	require.True(t, ok)
	require.Equal(t, "name of the animal.", name.Description)
}
