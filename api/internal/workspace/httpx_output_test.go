package workspace

import "testing"

func TestHTTPXOutput(t *testing.T) {
	for _, raw := range []string{"", "  ", "{", "null", "{}", `{"status_code":999}`} {
		if _, err := parseHTTPXOutput([]byte(raw)); err == nil {
			t.Errorf("accepted invalid observation %q", raw)
		}
	}
	got, err := parseHTTPXOutput([]byte(`{"status_code":404,"title":"Fixture"}`))
	if err != nil || got.Status != 404 || got.Title != "Fixture" {
		t.Fatalf("unexpected observation: %+v, %v", got, err)
	}
}
