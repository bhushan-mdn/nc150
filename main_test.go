package main

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadCatalog(t *testing.T) {
	sections, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if got := countCanonicalProblems(sections); got != 150 {
		t.Fatalf("got %d canonical problems, want 150", got)
	}
	if got := countProblems(sections); got != 152 {
		t.Fatalf("got %d displayed problems, want 150 plus two supplemental", got)
	}
	if _, ok := findProblem(sections, "two-sum"); !ok {
		t.Fatal("expected to find Two Sum")
	}
}

func TestProgressStorePersistsStatus(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "progress.json")
	store, err := openProgressStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.set("two-sum", "review"); err != nil {
		t.Fatal(err)
	}
	reopened, err := openProgressStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.snapshot()["two-sum"].Status; got != "review" {
		t.Fatalf("got status %q, want review", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("progress file permissions are too open: %o", info.Mode().Perm())
	}
}

func TestProgressStoreToggleStarPreservesStatus(t *testing.T) {
	store, err := openProgressStore(filepath.Join(t.TempDir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.set("binary-search", "review"); err != nil {
		t.Fatal(err)
	}
	if err := store.setFocusMembership("binary-search", true); err != nil {
		t.Fatal(err)
	}
	record := store.snapshot()["binary-search"]
	if record.Status != "review" || !record.Starred {
		t.Fatalf("got %+v, want review and starred", record)
	}
}

func TestReviewHistoryAndSpacing(t *testing.T) {
	store, err := openProgressStore(filepath.Join(t.TempDir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.logAttempt("two-sum"); err != nil {
		t.Fatal(err)
	}
	if got := store.snapshot()["two-sum"].AttemptCount; got != 1 {
		t.Fatalf("attempt count = %d, want 1", got)
	}
	if err := store.set("two-sum", "attempted"); err != nil {
		t.Fatal(err)
	}
	if err := store.set("two-sum", "solved"); err != nil {
		t.Fatal(err)
	}
	record := store.snapshot()["two-sum"]
	if record.NextReviewAt == nil || record.NextReviewAt.Before(time.Now().Add(23*time.Hour)) {
		t.Fatalf("first solve should schedule a review about one day out: %+v", record)
	}
	if err := store.set("two-sum", "review"); err != nil {
		t.Fatal(err)
	}
	if got := effectiveStatus(store.snapshot()["two-sum"], time.Now()); got != "review" {
		t.Fatalf("effective status = %q, want review", got)
	}
	if err := store.markReviewed("two-sum"); err != nil {
		t.Fatal(err)
	}
	record = store.snapshot()["two-sum"]
	if record.ReviewCount != 1 || record.NextReviewAt == nil || record.NextReviewAt.Before(time.Now().Add(2*24*time.Hour)) || len(record.History) < 4 {
		t.Fatalf("review should be recorded and rescheduled: %+v", record)
	}
}

func TestMarkReviewedReturnsProblemToSolved(t *testing.T) {
	sections, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	lists, err := loadProblemLists(sections)
	if err != nil {
		t.Fatal(err)
	}
	store, err := openProgressStore(filepath.Join(t.TempDir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.set("two-sum", "review"); err != nil {
		t.Fatal(err)
	}
	app := &application{sections: sections, lists: lists, store: store}
	req := httptest.NewRequest(http.MethodPost, "/problem/two-sum/reviewed?list=focus70", nil)
	req.SetPathValue("id", "two-sum")
	response := httptest.NewRecorder()
	app.markProblemReviewed(response, req)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("got HTTP %d, want redirect", response.Code)
	}
	if got := effectiveStatus(store.snapshot()["two-sum"], time.Now()); got != "solved" {
		t.Fatalf("review completion left item at %q, want solved", got)
	}
	for _, section := range app.pageData("focus70", false).Sections {
		for _, problem := range section.Problems {
			if problem.ID == "two-sum" && problem.Status != "solved" {
				t.Fatalf("rendered status = %q, want solved", problem.Status)
			}
		}
	}
}

func TestFocus70MembershipIsEditable(t *testing.T) {
	sections, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	lists, err := loadProblemLists(sections)
	if err != nil {
		t.Fatal(err)
	}
	store, err := openProgressStore(filepath.Join(t.TempDir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := &application{sections: sections, lists: lists, store: store}
	if got := app.pageData("focus70", false).Total; got != 70 {
		t.Fatalf("initial Focus 70 size = %d, want 70", got)
	}
	if err := store.setFocusMembership("set-matrix-zeroes", true); err != nil {
		t.Fatal(err)
	}
	if got := app.pageData("focus70", false).Total; got != 71 {
		t.Fatalf("adding a problem should raise Focus 70 to 71; got %d", got)
	}
	if err := store.setFocusMembership("contains-duplicate", false); err != nil {
		t.Fatal(err)
	}
	if got := app.pageData("focus70", false).Total; got != 70 {
		t.Fatalf("removing a problem should return Focus 70 to 70; got %d", got)
	}
}

func TestProgressStoreSeedsCompletedItems(t *testing.T) {
	sections, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	store, err := openProgressStore(filepath.Join(t.TempDir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	lists, err := loadProblemLists(sections)
	if err != nil {
		t.Fatal(err)
	}
	focusIDs := problemIDsForList(sections, lists["focus70"].IDs)
	focus70AddedIDs := problemIDsForLeetCodeIDs(sections, []int{105, 297, 417, 212, 1143, 518, 253, 1584, 230, 377})
	if err := store.seedFocusStars(focusIDs, focus70AddedIDs); err != nil {
		t.Fatal(err)
	}
	if len(coreCompletedIDs) != 28 {
		t.Fatalf("got %d core items, want 28", len(coreCompletedIDs))
	}
	for _, id := range coreCompletedIDs {
		if _, ok := findProblem(sections, id); !ok {
			t.Errorf("core progress ID %q is not in the catalog", id)
		}
		if got := store.snapshot()[id].Status; got != "solved" {
			t.Errorf("%s status = %q, want solved", id, got)
		}
	}
	for _, id := range blockBCompletedIDs {
		if _, ok := findProblem(sections, id); !ok {
			t.Errorf("Block B progress ID %q is not in the catalog", id)
		}
		record := store.snapshot()[id]
		if record.Status != "solved" || !record.Starred {
			t.Errorf("%s record = %+v, want solved and starred", id, record)
		}
	}
	for _, id := range supplementalCompletedIDs {
		if got := store.snapshot()[id].Status; got != "solved" {
			t.Errorf("%s status = %q, want solved", id, got)
		}
		if _, ok := findProblem(sections, id); !ok {
			t.Errorf("supplemental progress ID %q is not in the catalog", id)
		}
	}
	if len(focusIDs) != 70 {
		t.Fatalf("got %d Focus 70 IDs, want 70", len(focusIDs))
	}
	for _, id := range focusIDs {
		if !store.snapshot()[id].Starred {
			t.Errorf("Focus 70 item %q is not starred", id)
		}
	}
}

func TestFocus70MigrationStarsOnlyNewMembers(t *testing.T) {
	sections, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	lists, err := loadProblemLists(sections)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "progress.json")
	previous := progressFile{
		Version: 2, DefaultsApplied: true, FocusStarsApplied: true,
		Progress: map[string]progressRecord{
			"two-sum": {Status: "solved"},
		},
	}
	data, err := json.Marshal(previous)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := openProgressStore(path)
	if err != nil {
		t.Fatal(err)
	}
	allIDs := problemIDsForList(sections, lists["focus70"].IDs)
	addedIDs := problemIDsForLeetCodeIDs(sections, []int{105, 297, 417, 212, 1143, 518, 253, 1584, 230, 377})
	if err := store.seedFocusStars(allIDs, addedIDs); err != nil {
		t.Fatal(err)
	}
	if store.snapshot()["two-sum"].Starred {
		t.Fatal("an existing manual unstar should not be overwritten during migration")
	}
	for _, id := range addedIDs {
		if !store.snapshot()[id].Starred {
			t.Errorf("new Focus 70 item %q was not starred", id)
		}
	}
}

func TestPageDataSummarizesStatuses(t *testing.T) {
	sections, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	store, err := openProgressStore(filepath.Join(t.TempDir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	for id, status := range map[string]string{
		"two-sum":            "solved",
		"valid-anagram":      "attempted",
		"contains-duplicate": "review",
	} {
		if err := store.set(id, status); err != nil {
			t.Fatal(err)
		}
	}
	lists, err := loadProblemLists(sections)
	if err != nil {
		t.Fatal(err)
	}
	app := &application{sections: sections, lists: lists, store: store}
	full := app.pageData("nc150", false)
	if full.Total != 150 || full.Solved != 31 || full.Attempted != 1 || full.Review != 1 || full.NotStarted != 117 {
		t.Fatalf("unexpected summary: %+v", full)
	}
	review := app.pageData("nc150", true)
	if review.Total != 1 || review.Review != 1 {
		t.Fatalf("unexpected review queue summary: %+v", review)
	}
	focus := app.pageData("focus70", false)
	if focus.Total != 70 || focus.Solved != 31 {
		t.Fatalf("unexpected Focus 70 summary: %+v", focus)
	}
}

func TestProblemListsHaveExpectedCounts(t *testing.T) {
	sections, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	lists, err := loadProblemLists(sections)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]int{"nc150": 150, "b75": 75, "focus70": 70} {
		if got := len(lists[key].Counted); got != want {
			t.Errorf("%s has %d counted problems, want %d", key, got, want)
		}
	}
	store, err := openProgressStore(filepath.Join(t.TempDir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := &application{sections: sections, lists: lists, store: store}
	for key, want := range map[string]int{"nc150": 150, "b75": 75, "focus70": 70} {
		data := app.pageData(key, false)
		if data.Total != want {
			t.Errorf("%s summary has %d problems, want %d", key, data.Total, want)
		}
		wantPages := 1
		if key == "nc150" {
			wantPages = 2
		}
		if got := len(makePrintPages(data.Sections, key, false)); got != wantPages {
			t.Errorf("%s print layout has %d pages, want %d", key, got, wantPages)
		}
	}
}

func TestDesignChecklistTracksAndProgress(t *testing.T) {
	design, err := loadDesignChecklists()
	if err != nil {
		t.Fatal(err)
	}
	store, err := openProgressStore(filepath.Join(t.TempDir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	itemID := design[0].Items[0].ID
	if err := store.set("design:"+itemID, "solved"); err != nil {
		t.Fatal(err)
	}
	app := &application{design: design, store: store}
	all := app.designData("all")
	lld := app.designData("lld")
	hld := app.designData("hld")
	behavioral := app.designData("behavioral")
	if all.Total != 20 || all.Solved != 1 || lld.Total != 5 || lld.Solved != 1 || hld.Total != 8 || hld.Solved != 0 || behavioral.Total != 7 {
		t.Fatalf("unexpected design summaries: all=%+v lld=%+v hld=%+v behavioral=%+v", all, lld, hld, behavioral)
	}
}

func TestTemplatesRender(t *testing.T) {
	sections, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	store, err := openProgressStore(filepath.Join(t.TempDir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	templates, err := template.ParseFS(templateFiles, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	lists, err := loadProblemLists(sections)
	if err != nil {
		t.Fatal(err)
	}
	app := &application{sections: sections, lists: lists, store: store, templates: templates}
	if got := app.validListKey(""); got != "focus70" {
		t.Fatalf("default DSA list = %q, want focus70", got)
	}
	var output strings.Builder
	if err := templates.ExecuteTemplate(&output, "index.html", app.pageData("nc150", false)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Contains Duplicate") || !strings.Contains(output.String(), "Topic navigation") || !strings.Contains(output.String(), "theme-toggle") || !strings.Contains(output.String(), "Focus 70") || strings.Contains(output.String(), "Blind 75") || !strings.Contains(output.String(), "/static/app.css") || !strings.Contains(output.String(), "walkccc.me/LeetCode/problems/252/") {
		t.Fatal("index template is missing expected content")
	}
	if !strings.Contains(output.String(), "class=\"status-picker\"") || strings.Contains(output.String(), "<select") {
		t.Fatal("status control should render as an explicit dropdown, not a native select")
	}
	output.Reset()
	printData := app.pageData("nc150", false)
	printData.PrintPages = makePrintPages(printData.Sections, printData.ListKey, false)
	if len(printData.PrintPages) != 2 {
		t.Fatalf("got %d print pages, want 2", len(printData.PrintPages))
	}
	for i, page := range printData.PrintPages {
		problemCount := 0
		for _, row := range append(append([]printRow{}, page.Left...), page.Right...) {
			if !row.IsPattern {
				problemCount++
			}
		}
		want := 76
		if i == 1 {
			want = 75
		}
		if problemCount != want {
			t.Errorf("page %d has %d problems, want %d", i+1, problemCount, want)
		}
	}
	if err := templates.ExecuteTemplate(&output, "print.html", printData); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "window.print()") || !strings.Contains(output.String(), "Longest Consecutive Sequence") || !strings.Contains(output.String(), "class=\"lc\">LC#") {
		t.Fatal("print template is missing expected content")
	}
	output.Reset()
	design, err := loadDesignChecklists()
	if err != nil {
		t.Fatal(err)
	}
	app.design = design
	allPrep := app.allPrepPrintData()
	if !allPrep.Compact || len(allPrep.PrintPages) != 2 {
		t.Fatalf("all-prep print should be compact and two pages: compact=%v pages=%d", allPrep.Compact, len(allPrep.PrintPages))
	}
	combinedCount := 0
	for _, page := range allPrep.PrintPages {
		for _, row := range append(append([]printRow{}, page.Left...), page.Right...) {
			if !row.IsPattern {
				combinedCount++
			}
		}
	}
	if combinedCount != 172 {
		t.Fatalf("combined print has %d rows, want 172", combinedCount)
	}
	if err := templates.ExecuteTemplate(&output, "design.html", app.designData("all")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Bounded Worker Pool with Context Shutdown") || !strings.Contains(output.String(), "Real-Time Chat Service") {
		t.Fatal("design template is missing checklist items")
	}
	output.Reset()
	if err := templates.ExecuteTemplate(&output, "design-print.html", app.designData("all")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Interview checklist") || !strings.Contains(output.String(), "Token Bucket Rate Limiter") || !strings.Contains(output.String(), "Owning an ambiguous project") {
		t.Fatal("design print template is missing checklist content")
	}
	output.Reset()
	if err := templates.ExecuteTemplate(&output, "print.html", allPrep); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "All prep") || !strings.Contains(output.String(), "Real-Time Chat Service") || !strings.Contains(output.String(), "Combination Sum IV") {
		t.Fatal("combined print template is missing DSA/LLD/HLD content")
	}
}

func countProblems(sections []catalogSection) int {
	total := 0
	for _, section := range sections {
		total += len(section.Problems)
	}
	return total
}

func countCanonicalProblems(sections []catalogSection) int {
	total := 0
	for _, section := range sections {
		for _, problem := range section.Problems {
			if !problem.Supplemental {
				total++
			}
		}
	}
	return total
}
