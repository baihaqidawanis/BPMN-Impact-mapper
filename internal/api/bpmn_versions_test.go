package api_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/api"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmnver"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/filestore"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/wiring"
)

func TestBPMNVersionHistoryFlowsAndLegacyCompatibility(t *testing.T) {
	root := filepath.Join("..", "..", "testdata")
	oldBytes, err := os.ReadFile(filepath.Join(root, "bpmn", "old.bpmn"))
	if err != nil {
		t.Fatal(err)
	}
	newBytes, err := os.ReadFile(filepath.Join(root, "bpmn", "new.bpmn"))
	if err != nil {
		t.Fatal(err)
	}
	// Construct a valid v3 variant by adding a task inside the process element.
	v3XML := string(newBytes)
	switch {
	case strings.Contains(v3XML, "</bpmn:process>"):
		v3XML = strings.Replace(v3XML, "</bpmn:process>", `  <bpmn:task id="Task_AuditReview" name="Audit Review Result"/>`+"\n  </bpmn:process>", 1)
	case strings.Contains(v3XML, "</process>"):
		v3XML = strings.Replace(v3XML, "</process>", `  <task id="Task_AuditReview" name="Audit Review Result"/>`+"\n  </process>", 1)
	default:
		t.Fatal("unexpected new.bpmn closing process tag")
	}

	dataDir := t.TempDir()
	handler := api.Handler{
		Analyzer: wiring.NewAnalyzer(),
		Store:    filestore.ReportStore{Root: filepath.Join(dataDir, "analyses")},
		Versions: filestore.NewBPMNVersionStore(filepath.Join(dataDir, "bpmn-versions")),
		TempRoot: filepath.Join(dataDir, "tmp"),
	}

	// Flow 1: Save v1, deduplicate v1, save v2 and v3 under a confirmed process.
	lvl := 3
	saveReq := func(payload bpmnver.SaveVersionInput) (*httptest.ResponseRecorder, bpmnver.SaveVersionResult) {
		body, _ := json.Marshal(payload)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/bpmn-versions/versions", bytes.NewReader(body)))
		var res bpmnver.SaveVersionResult
		if rec.Code == http.StatusCreated || rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
				t.Fatalf("decode save version response: %v body=%s", err, rec.Body.String())
			}
		}
		return rec, res
	}

	rec1, v1 := saveReq(bpmnver.SaveVersionInput{
		Repository:     "synthetic-erp",
		RepositoryPath: filepath.Join(root, "repository"),
		ProcessName:    "Review PR",
		Note:           "Baseline v1",
		Level:          &lvl,
		FileName:       "old.bpmn",
		XML:            string(oldBytes),
	})
	if rec1.Code != http.StatusCreated || v1.Deduplicated || v1.Version.Label != "v1" {
		t.Fatalf("save v1 status=%d res=%+v body=%s", rec1.Code, v1, rec1.Body.String())
	}

	// Re-saving identical XML into the same process reuses v1 (HTTP 200, deduplicated=true).
	rec1Dup, v1Dup := saveReq(bpmnver.SaveVersionInput{
		ProcessID: v1.Process.ID,
		Label:     "should-not-create",
		XML:       string(oldBytes),
	})
	if rec1Dup.Code != http.StatusOK || !v1Dup.Deduplicated || v1Dup.Version.ID != v1.Version.ID {
		t.Fatalf("expected deduplicated v1, status=%d res=%+v", rec1Dup.Code, v1Dup)
	}

	rec2, v2 := saveReq(bpmnver.SaveVersionInput{
		ProcessID: v1.Process.ID,
		Note:      "Revision v2",
		FileName:  "new.bpmn",
		XML:       string(newBytes),
	})
	if rec2.Code != http.StatusCreated || v2.Version.Label != "v2" {
		t.Fatalf("save v2 status=%d res=%+v", rec2.Code, v2)
	}

	rec3, v3 := saveReq(bpmnver.SaveVersionInput{
		ProcessID: v1.Process.ID,
		Note:      "Revision v3",
		FileName:  "v3.bpmn",
		XML:       v3XML,
	})
	if rec3.Code != http.StatusCreated || v3.Version.Label != "v3" {
		t.Fatalf("save v3 status=%d res=%+v", rec3.Code, v3)
	}

	// Flow 2: Compare v1 and v3 without re-uploading, reusing the standard analysis pipeline.
	cmpBody, _ := json.Marshal(map[string]any{
		"process_id":        v1.Process.ID,
		"before_version_id": v1.Version.ID,
		"after_version_id":  v3.Version.ID,
		"repo_path":         filepath.Join(root, "repository"),
		"method":            "bm25",
		"top_k":             10,
	})
	cmpRec := httptest.NewRecorder()
	handler.ServeHTTP(cmpRec, httptest.NewRequest(http.MethodPost, "/api/v1/bpmn-versions/compare", bytes.NewReader(cmpBody)))
	if cmpRec.Code != http.StatusCreated {
		t.Fatalf("compare v1->v3 status=%d body=%s", cmpRec.Code, cmpRec.Body.String())
	}
	var cmpReport domain.Report
	if err := json.Unmarshal(cmpRec.Body.Bytes(), &cmpReport); err != nil {
		t.Fatalf("decode compare report: %v", err)
	}
	if cmpReport.AnalysisID == "" || len(cmpReport.Changes) == 0 {
		t.Fatalf("expected non-empty compare report: %+v", cmpReport)
	}

	// Verify the generated analysis and its saved BPMN inputs + referenced versions remain openable.
	getReportRec := httptest.NewRecorder()
	handler.ServeHTTP(getReportRec, httptest.NewRequest(http.MethodGet, "/api/v1/analyses/"+cmpReport.AnalysisID, nil))
	if getReportRec.Code != http.StatusOK {
		t.Fatalf("reopen compared analysis status=%d", getReportRec.Code)
	}
	getBPMNRec := httptest.NewRecorder()
	handler.ServeHTTP(getBPMNRec, httptest.NewRequest(http.MethodGet, "/api/v1/analyses/"+cmpReport.AnalysisID+"/bpmn-inputs.json", nil))
	if getBPMNRec.Code != http.StatusOK || !strings.Contains(getBPMNRec.Body.String(), "Task_AuditReview") {
		t.Fatalf("reopen compared BPMN inputs status=%d", getBPMNRec.Code)
	}
	getV3Rec := httptest.NewRecorder()
	handler.ServeHTTP(getV3Rec, httptest.NewRequest(http.MethodGet, "/api/v1/bpmn-versions/versions/"+v3.Version.ID, nil))
	if getV3Rec.Code != http.StatusOK || !strings.Contains(getV3Rec.Body.String(), "Task_AuditReview") {
		t.Fatalf("open v3 XML status=%d", getV3Rec.Code)
	}

	// Flow 3: Legacy manual upload still works, old saved analysis remains openable,
	// and can be explicitly linked into Version History (reusing existing v1 & v2 XML).
	var formBuf bytes.Buffer
	mw := multipart.NewWriter(&formBuf)
	_ = mw.WriteField("repo_path", filepath.Join(root, "repository"))
	_ = mw.WriteField("repository_name", "synthetic-erp")
	_ = mw.WriteField("method", "bm25")
	fwOld, _ := mw.CreateFormFile("old_bpmn", "old.bpmn")
	_, _ = fwOld.Write(oldBytes)
	fwNew, _ := mw.CreateFormFile("new_bpmn", "new.bpmn")
	_, _ = fwNew.Write(newBytes)
	_ = mw.Close()

	legacyReq := httptest.NewRequest(http.MethodPost, "/api/v1/analyses", &formBuf)
	legacyReq.Header.Set("Content-Type", mw.FormDataContentType())
	legacyRec := httptest.NewRecorder()
	handler.ServeHTTP(legacyRec, legacyReq)
	if legacyRec.Code != http.StatusCreated {
		t.Fatalf("legacy manual upload status=%d body=%s", legacyRec.Code, legacyRec.Body.String())
	}
	var legacyReport domain.Report
	if err := json.Unmarshal(legacyRec.Body.Bytes(), &legacyReport); err != nil {
		t.Fatal(err)
	}

	// Reopen old saved analysis directly via legacy endpoint.
	reopenOld := httptest.NewRecorder()
	handler.ServeHTTP(reopenOld, httptest.NewRequest(http.MethodGet, "/api/v1/analyses/"+legacyReport.AnalysisID, nil))
	if reopenOld.Code != http.StatusOK {
		t.Fatalf("reopen legacy saved analysis status=%d", reopenOld.Code)
	}

	// Explicitly link the legacy saved analysis into the existing Review PR process.
	linkBody, _ := json.Marshal(map[string]any{
		"analysis_id": legacyReport.AnalysisID,
		"process_id":  v1.Process.ID,
	})
	linkRec := httptest.NewRecorder()
	handler.ServeHTTP(linkRec, httptest.NewRequest(http.MethodPost, "/api/v1/bpmn-versions/link-analysis", bytes.NewReader(linkBody)))
	if linkRec.Code != http.StatusOK {
		t.Fatalf("link legacy analysis status=%d body=%s", linkRec.Code, linkRec.Body.String())
	}
	var linkRes struct {
		Process            bpmnver.Process        `json:"process"`
		BeforeVersion      bpmnver.VersionSummary `json:"before_version"`
		AfterVersion       bpmnver.VersionSummary `json:"after_version"`
		BeforeDeduplicated bool                   `json:"before_deduplicated"`
		AfterDeduplicated  bool                   `json:"after_deduplicated"`
	}
	if err := json.Unmarshal(linkRec.Body.Bytes(), &linkRes); err != nil {
		t.Fatal(err)
	}
	if !linkRes.BeforeDeduplicated || !linkRes.AfterDeduplicated {
		t.Fatalf("expected legacy Before/After to reuse existing v1 & v2, got %+v", linkRes)
	}
	if linkRes.BeforeVersion.ID != v1.Version.ID || linkRes.AfterVersion.ID != v2.Version.ID {
		t.Fatalf("linked version IDs mismatch: got %s/%s want %s/%s", linkRes.BeforeVersion.ID, linkRes.AfterVersion.ID, v1.Version.ID, v2.Version.ID)
	}

	// Reject comparing versions from two different processes.
	otherRec, otherV1 := saveReq(bpmnver.SaveVersionInput{
		Repository:  "synthetic-erp",
		ProcessName: "Other Process",
		XML:         string(oldBytes),
	})
	if otherRec.Code != http.StatusCreated {
		t.Fatalf("save other process status=%d", otherRec.Code)
	}
	crossBody, _ := json.Marshal(map[string]any{
		"process_id":        v1.Process.ID,
		"before_version_id": v1.Version.ID,
		"after_version_id":  otherV1.Version.ID,
		"repo_path":         filepath.Join(root, "repository"),
		"method":            "bm25",
	})
	crossRec := httptest.NewRecorder()
	handler.ServeHTTP(crossRec, httptest.NewRequest(http.MethodPost, "/api/v1/bpmn-versions/compare", bytes.NewReader(crossBody)))
	if crossRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when comparing versions from different processes, got %d", crossRec.Code)
	}
}
