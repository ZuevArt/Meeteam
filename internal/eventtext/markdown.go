package eventtext

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	mdtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var descriptionMarkdown = goldmark.New(goldmark.WithExtensions(extension.GFM))
var escapedFormatting = regexp.MustCompile(`\\([*_~>#])`)
var descriptionURL = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s<>]+`)
var emptyResourceLabel = regexp.MustCompile(`(?i)^(?:link|url|ссылка|sample\s+(?:ppt|presentation)|пример\s+презентации)\s*:?\s*$`)

// Markdown is parsed as structure, never rendered as HTML. This preserves nested
// emphasis, readable list items and link labels while discarding formatting syntax.
func markdownPlain(value string) string {
	source := []byte(escapedFormatting.ReplaceAllString(value, "$1"))
	root := descriptionMarkdown.Parser().Parse(mdtext.NewReader(source))
	var out strings.Builder
	brokenHeadings := map[ast.Node]string{}
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch node := n.(type) {
		case *ast.Image:
			return ast.WalkSkipChildren, nil
		case *ast.AutoLink:
			if entering {
				if node.AutoLinkType == ast.AutoLinkEmail {
					out.Write(node.Label(source))
				} else {
					out.Write(node.URL(source))
				}
			}
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			if entering {
				if node.IsRaw() {
					out.Write(node.Value(source))
				} else {
					value := string(util.UnescapePunctuations(node.Value(source)))
					// Some sources publish a spaced opener or truncate a bold
					// heading. Goldmark correctly treats it as literal text;
					// clean that broken heading without changing inline code.
					if node.PreviousSibling() == nil && node.Parent().Kind() != ast.KindCodeSpan {
						trimmed := strings.TrimSpace(value)
						for _, marker := range []string{"**", "__"} {
							if strings.HasPrefix(trimmed, marker) {
								rest := strings.TrimPrefix(trimmed, marker)
								if strings.HasPrefix(rest, " ") || !strings.Contains(rest, marker) {
									value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), marker))
									brokenHeadings[node.Parent()] = marker
								}
							}
						}
					}
					if marker, ok := brokenHeadings[node.Parent()]; ok && node.NextSibling() == nil {
						value = strings.TrimSuffix(value, marker)
					}
					out.WriteString(value)
				}
				if node.HardLineBreak() {
					out.WriteByte('\n')
				} else if node.SoftLineBreak() {
					out.WriteByte(' ')
				}
			}
		case *ast.String:
			if entering {
				out.Write(node.Value)
			}
		case *ast.RawHTML:
			if entering {
				out.Write(node.Segments.Value(source))
			}
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			if entering {
				out.Write(n.Lines().Value(source))
				out.WriteString("\n\n")
			}
			return ast.WalkSkipChildren, nil
		case *ast.ListItem:
			if entering {
				out.WriteString("\n• ")
			} else {
				out.WriteString("\n\n")
			}
		case *extast.TaskCheckBox:
			if entering {
				if node.IsChecked {
					out.WriteString("☑ ")
				} else {
					out.WriteString("☐ ")
				}
			}
		case *extast.TableCell:
			if !entering {
				out.WriteString("  ")
			}
		case *extast.TableHeader, *extast.TableRow:
			if !entering {
				out.WriteByte('\n')
			}
		case *ast.Paragraph, *ast.Heading, *ast.Blockquote:
			if !entering {
				out.WriteString("\n\n")
			}
		}
		return ast.WalkContinue, nil
	})
	lines := []string{}
	for _, line := range strings.Split(out.String(), "\n") {
		line = descriptionURL.ReplaceAllString(string(util.UnescapePunctuations([]byte(line))), "")
		line = strings.TrimSpace(whitespace.ReplaceAllString(line, " "))
		if line == "" || emptyResourceLabel.MatchString(line) {
			continue
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n\n")
}
