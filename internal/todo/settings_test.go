package todo

import (
	"encoding/json"
	"math"
	"testing"
)

func TestStoreSettings(t *testing.T) {
	s := testStore(t)
	flags := map[string]any{"sound": false, "window": map[string]any{"position": []int{2, 3}}}
	if err := s.SetSettings(flags); err != nil {
		t.Fatal(err)
	}
	flags["window"].(map[string]any)["position"] = 4
	s.Settings()["window"].(map[string]any)["position"] = 5
	if err := s.SetSettings(map[string]any{"sound": true}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSettings(map[string]any{"sound": false, "opacity": math.NaN()}); err == nil {
		t.Fatal("invalid settings accepted")
	}
	s = reopenTestStore(t, s.path)
	raw, _ := json.Marshal(s.Settings())
	if string(raw) != `{"sound":true,"window":{"position":[2,3]}}` {
		t.Fatal(string(raw))
	}
}
