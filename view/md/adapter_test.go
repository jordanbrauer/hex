package md_test

import (
	"embed"
	"io/fs"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/view/md"
)

//go:embed testdata-bad
var badFS embed.FS

func TestPreprocess_safeMarkdownDefaults(t *testing.T) {
	source, err := fs.ReadFile(sub(t), "safe.md")
	if err != nil {
		t.Fatalf("read safe.md: %v", err)
	}

	out, err := md.Preprocess("safe.md", source)
	if err != nil {
		t.Fatalf("Preprocess: %v", err)
	}

	if !strings.Contains(out, "<h1") {
		t.Errorf("heading missing:\n%s", out)
	}

	if strings.Contains(out, "<script>") || strings.Contains(out, "alert(1)") {
		t.Errorf("raw HTML passed through by default:\n%s", out)
	}

	if strings.Contains(out, `id="custom"`) {
		t.Errorf("heading attribute rendered without opt-in:\n%s", out)
	}

	if strings.Contains(out, "<dl>") {
		t.Errorf("definition list rendered by default:\n%s", out)
	}
}

func TestPreprocess_strictFrontmatterErrorsNameTheFile(t *testing.T) {
	source, err := fs.ReadFile(badFS, "testdata-bad/broken.md")
	if err != nil {
		t.Fatalf("read broken.md: %v", err)
	}

	_, err = md.Preprocess("broken.md", source)
	if err == nil {
		t.Fatal("Preprocess = nil error, want frontmatter error")
	}

	if !strings.Contains(err.Error(), "broken.md") {
		t.Errorf("error = %v, want it to name broken.md", err)
	}
}
