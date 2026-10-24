package mcpserver

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// manualText is the Hewn manual for agents (design §8). It is the server's
// instructions, the resource hewn://manual and part of get_next_session. The
// behavioural rules live here and nowhere else: tool descriptions describe
// (decision 0015).
//
//go:embed manual.md
var manualText string

// manualVersion is the manual's version (decision 0053): the edition its
// title gives, then the first 8 hex digits of the text's SHA-256, so it
// changes whenever the text does.
var manualVersion = versionOf(manualText)

// manualURI is where the manual is served as a resource.
const manualURI = "hewn://manual"

var edition = regexp.MustCompile(`\((v[0-9]+)\)$`)

// versionOf is the version of a manual whose text is text: "v2.25f6f62b".
// It panics if the title has no edition, which would be a bad build.
func versionOf(text string) string {
	title, _, _ := strings.Cut(text, "\n")
	m := edition.FindStringSubmatch(title)
	if m == nil {
		panic(fmt.Sprintf("mcpserver: the manual's title %q has no edition such as (v2)", title))
	}
	sum := sha256.Sum256([]byte(text))
	return m[1] + "." + hex.EncodeToString(sum[:4])
}

// addResources registers the manual as a resource, as markdown, with a cache
// hint: it is fixed for the life of the binary.
func (s *server) addResources() {
	s.mcp.AddResource(&mcp.Resource{
		URI:   manualURI,
		Name:  "manual",
		Title: "Hewn manual for agents",
		Description: "How an agent uses Hewn's tools, version " + manualVersion + ": the same text as the server instructions " +
			"and get_next_session's manual.",
		MIMEType: "text/markdown",
		Size:     int64(len(manualText)),
	}, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{
			Cacheable: fixedForAnHour,
			Contents:  []*mcp.ResourceContents{{URI: manualURI, MIMEType: "text/markdown", Text: manualText}},
		}, nil
	})
}
