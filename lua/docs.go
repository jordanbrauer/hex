package lua

import (
	"fmt"
	"io/fs"
	"strings"
)

// ParseDoc splits embedded module documentation into its short and long
// descriptions. The first paragraph is the short description; everything
// after the first blank line is the long description.
//
// Binding packages keep the source in a real module.md next to the code and
// embed it:
//
//	//go:embed module.md
//	var moduleMD string
//
//	short, long := lua.ParseDoc(moduleMD)
func ParseDoc(source string) (short, long string) {
	text := strings.TrimSpace(source)
	if text == "" {
		return "", ""
	}

	if i := strings.Index(text, paragraphSeparator); i >= 0 {
		return strings.TrimSpace(text[:i]), strings.TrimSpace(text[i+len(paragraphSeparator):])
	}

	return text, ""
}

// FuncDoc reads a module function's markdown documentation from fsys at
// docs/<name>.md and trims the surrounding whitespace. Binding packages
// embed the directory:
//
//	//go:embed docs/*.md
//	var docsFS embed.FS
//
//	lua.FuncDoc(docsFS, "get")
//
// Missing docs panic: metadata is embedded at build time, so absence is a
// programming error, not a runtime condition.
func FuncDoc(fsys fs.FS, name string) string {
	data, err := fs.ReadFile(fsys, "docs/"+name+".md")
	if err != nil {
		panic(fmt.Sprintf("lua: read function doc %q: %v", name, err))
	}

	return strings.TrimSpace(string(data))
}

// paragraphSeparator divides a markdown document into paragraphs.
const paragraphSeparator = "\n\n"
