package helper

import (
	"elevenbox/internal/model"
	"encoding/json"
	"reflect"
	"testing"
)

func TestDesktopSettingsBoundary(t *testing.T) {
	req := StartRequest{Selected: "n", Secret: "test", Settings: model.AppSettings{MixedPort: 7890, TunEnabled: true, Theme: "dark", AccentColor: "sky"}}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var got StartRequest
	req.Settings.AccentColor = ""
	if err = json.Unmarshal(raw, &got); err != nil || !reflect.DeepEqual(req, got) {
		t.Fatal(err, got)
	}
	for _, key := range []string{"accentColor", "reducedMotion", "hotkeys", "associateClashScheme", "autoProbeExitInfo", "futureSetting"} {
		if json.Unmarshal([]byte(`{"settings":{"`+key+`":null}}`), &got) == nil {
			t.Fatal(key)
		}
	}
}
