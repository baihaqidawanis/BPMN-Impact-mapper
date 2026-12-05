package api

import "testing"

func TestWebRequestMultiLevelOption(t *testing.T) {
	files := map[string]string{"old_bpmn": "old", "new_bpmn": "new"}
	for value, want := range map[string]bool{"": false, "false": false, "true": true, "on": true} {
		request, err := webRequest(map[string]string{"repo_path": "C:/repo", "multi_level": value}, files)
		if err != nil || request.MultiLevel != want {
			t.Fatalf("%q: multi=%v err=%v", value, request.MultiLevel, err)
		}
	}
	if _, err := webRequest(map[string]string{"repo_path": "C:/repo", "multi_level": "maybe"}, files); err == nil {
		t.Fatal("invalid multi_level accepted")
	}
	if !validTextField("multi_level") {
		t.Fatal("multi_level must be an accepted form field")
	}
}
