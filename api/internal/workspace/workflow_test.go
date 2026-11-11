package workspace

import (
	"strings"
	"testing"
)

func TestWorkflowTextBoundsAndRedaction(t *testing.T) {
	clean, ok := workflowText("  Fix deployed\nCookie: privateCookie\napi_key=privateKey  ", 16000, true)
	if !ok || !strings.HasPrefix(clean, "Fix deployed") || strings.Contains(clean, "privateCookie") || strings.Contains(clean, "privateKey") {
		t.Fatal("workflow note redaction lost content or retained credentials")
	}
	for _, value := range []string{"   ", "null\x00value", strings.Repeat("x", 101)} {
		if _, ok := workflowText(value, 100, true); ok {
			t.Fatal("invalid required workflow text accepted")
		}
	}
	if _, ok := workflowText("token=a", 8, true); ok {
		t.Fatal("redacted expansion exceeded storage bound")
	}
	if _, ok := workflowText("", 2000, false); !ok {
		t.Fatal("optional empty reference was rejected")
	}
}
