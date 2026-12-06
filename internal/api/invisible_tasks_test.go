package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvisibleTasksEndpointLabelsTauFixtures(t *testing.T) {
	root := filepath.Join("..", "..", "experiments", "simple-erp", "poc-patterns-tau")
	for dir, want := range map[string]string{"switch": "switch", "redo-pr-submit": "redo", "skip-l2": "skip"} {
		before, errB := os.ReadFile(filepath.Join(root, dir, "before.bpmn"))
		after, errA := os.ReadFile(filepath.Join(root, dir, "after.bpmn"))
		if errB != nil || errA != nil {
			t.Skip("tau fixtures unavailable")
		}
		payload, _ := json.Marshal(map[string]string{"before_xml": string(before), "after_xml": string(after)})
		recorder := httptest.NewRecorder()
		Handler{}.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/invisible-tasks", strings.NewReader(string(payload))))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: status %d %s", dir, recorder.Code, recorder.Body.String())
		}
		var response struct {
			Policy string `json:"policy"`
			Tasks  []struct {
				Kind    string   `json:"kind"`
				FlowIDs []string `json:"flow_ids"`
			} `json:"tasks"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response.Policy == "" || len(response.Tasks) != 1 || response.Tasks[0].Kind != want || len(response.Tasks[0].FlowIDs) == 0 {
			t.Fatalf("%s: %+v", dir, response)
		}
	}
}

func TestInvisibleTasksEndpointRejectsMissingXML(t *testing.T) {
	recorder := httptest.NewRecorder()
	Handler{}.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/invisible-tasks", strings.NewReader(`{"before_xml":""}`)))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status %d", recorder.Code)
	}
}
