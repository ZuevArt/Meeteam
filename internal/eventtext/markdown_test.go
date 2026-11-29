package eventtext

import (
	"fmt"
	"strings"
	"testing"
)

func TestInnerveDescriptionHasNoMarkdownOrResourceURL(t *testing.T) {
	input := `**Innerve 11** stands as **India’s Largest Student-Driven Hackathon**, organized by **Army Institute of Technology (AIT), Pune**.

> **Event Stages**

**24-Hour Grand Finale Hackathon**

January 29–30, 2027

> **Prize Pool**

- Cash prizes for the top-performing teams
- Custom problem statements worth **₹15,000 each**

For queries contact **innerve@aitpune.edu.in** or **+91 95094 40704**.

**Sample PPT**

Link: [https://tinyurl.com/4y7s76zj](https://tinyurl.com/4y7s76zj)`
	got := Plain(input)
	for _, bad := range []string{"**", "> ", "https://", "tinyurl", "Sample PPT", "Link:", "[", "]("} {
		if strings.Contains(got, bad) {
			t.Errorf("leftover %q in %s", bad, got)
		}
	}
	for _, want := range []string{"Innerve 11", "January 29–30, 2027", "₹15,000 each", "innerve@aitpune.edu.in", "+91 95094 40704", "Cash prizes"} {
		if !strings.Contains(got, want) {
			t.Errorf("lost %q in %s", want, got)
		}
	}
	if Plain(got) != got {
		t.Fatalf("cleanup must be stable: %q -> %q", got, Plain(got))
	}
}
func TestEscapedFormattingLinksAndCode(t *testing.T) {
	input := "\\*\\*Innerve 11\\*\\*\n\n\\> **Details**\n\nUse `Go` and [the SDK](https://example.com/sdk).\n\nhttps://tinyurl.com/example\n\n![poster](https://example.com/poster.png)"
	got := Plain(input)
	if strings.ContainsAny(got, "*`\\>") || strings.Contains(got, "https://") || !strings.Contains(got, "Use Go and the SDK.") {
		t.Fatal(got)
	}
}

func TestConcurrentMarkdownDescriptions(t *testing.T) {
	for i := 0; i < 12; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			if got := Plain("**Build** [tools](https://example.test) for users."); got != "Build tools for users." {
				t.Fatal(got)
			}
		})
	}
}

func TestMalformedProviderHeadings(t *testing.T) {
	for _, tc := range []struct{ in, want string }{{"** Participation Guidelines**", "Participation Guidelines"}, {"**FINTECH & …", "FINTECH & …"}, {"`__init__`", "__init__"}, {"Use `x**2` for powers.", "Use x**2 for powers."}} {
		if got := Plain(tc.in); got != tc.want {
			t.Errorf("%q got %q want %q", tc.in, got, tc.want)
		}
	}
}
