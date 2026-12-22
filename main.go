package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed neetcode-150.json
var catalogJSON []byte

//go:embed leetcode-ids.json
var leetcodeIDsJSON []byte

//go:embed practice-lists.json
var practiceListsJSON []byte

//go:embed design-checklists.json
var designChecklistsJSON []byte

//go:embed static/app.css
var appCSS []byte

//go:embed templates/*.html
var templateFiles embed.FS

type catalogSection struct {
	Pattern  string    `json:"pattern"`
	Problems []problem `json:"problems"`
}

type problem struct {
	ID           string `json:"-"`
	Number       int    `json:"-"`
	LeetCodeID   int    `json:"-"`
	Supplemental bool   `json:"-"`
	LeetCodeURL  string `json:"-"`
	CommunityURL string `json:"-"`
	Premium      bool   `json:"-"`
	Name         string `json:"name"`
	Difficulty   string `json:"difficulty"`
}

type progressRecord struct {
	Status       string          `json:"status"`
	UpdatedAt    time.Time       `json:"updated_at"`
	Starred      bool            `json:"starred,omitempty"`
	History      []progressEvent `json:"history,omitempty"`
	ReviewCount  int             `json:"review_count,omitempty"`
	AttemptCount int             `json:"attempt_count,omitempty"`
	NextReviewAt *time.Time      `json:"next_review_at,omitempty"`
}

type progressEvent struct {
	At     time.Time `json:"at"`
	Action string    `json:"action"`
	From   string    `json:"from,omitempty"`
	To     string    `json:"to,omitempty"`
}

type progressFile struct {
	Version           int                       `json:"version"`
	DefaultsApplied   bool                      `json:"defaults_applied"`
	FocusStarsApplied bool                      `json:"focus_stars_applied"`
	FocusStarsVersion int                       `json:"focus_stars_version"`
	FocusOverrides    map[string]bool           `json:"focus_overrides,omitempty"`
	Progress          map[string]progressRecord `json:"progress"`
}

type designChecklist struct {
	Track    string       `json:"track"`
	Category string       `json:"category"`
	Items    []designItem `json:"items"`
}

type historyView struct {
	When   string
	Action string
	From   string
	To     string
}

type designItem struct {
	ID         string `json:"-"`
	Name       string `json:"name"`
	Difficulty string `json:"difficulty"`
}

type designItemView struct {
	ID           string
	Name         string
	Difficulty   string
	Status       string
	Track        string
	NextReview   string
	ReviewCount  int
	AttemptCount int
	Due          bool
	History      []historyView
}

type designCategoryView struct {
	Category string
	Items    []designItemView
}

type designPageData struct {
	Track      string
	TrackName  string
	Categories []designCategoryView
	Total      int
	Solved     int
	Attempted  int
	Review     int
	NotStarted int
	Percent    int
}

type progressStore struct {
	mu                sync.RWMutex
	path              string
	entries           map[string]progressRecord
	defaultsApplied   bool
	focusStarsApplied bool
	focusStarsVersion int
	focusOverrides    map[string]bool
}

type sectionView struct {
	ID       string
	Pattern  string
	Problems []problemView
	Solved   int
	Total    int
	Percent  int
}

type topicNavItem struct {
	ID      string
	Name    string
	Solved  int
	Total   int
	Percent int
}

type difficultyStat struct {
	Name    string
	Solved  int
	Total   int
	Percent int
}

type problemView struct {
	problem
	Pattern      string
	Status       string
	Starred      bool
	ListKey      string
	ListNumber   int
	Reference    string
	NextReview   string
	ReviewCount  int
	AttemptCount int
	Due          bool
	History      []historyView
}

type pageData struct {
	Sections        []sectionView
	TopicNav        []topicNavItem
	PrintPages      []printPageView
	Total           int
	Solved          int
	Attempted       int
	Review          int
	NotStarted      int
	SolvedPercent   int
	CompleteTopics  int
	DifficultyStats []difficultyStat
	ReviewOnly      bool
	Compact         bool
	PageTitle       string
	ListKey         string
	ListName        string
	UpdatedAtLabel  string
}

type problemList struct {
	Name    string
	IDs     map[int]bool
	Counted map[int]bool
}

type printPageView struct {
	Number int
	Left   []printRow
	Right  []printRow
}

type printRow struct {
	Number       int
	Reference    string
	LeetCodeID   int
	Name         string
	Difficulty   string
	Status       string
	Pattern      string
	IsPattern    bool
	Starred      bool
	Supplemental bool
}

var validStatuses = map[string]bool{
	"new":       true,
	"attempted": true,
	"solved":    true,
	"review":    true,
}

var coreCompletedIDs = []string{
	"contains-duplicate",
	"valid-anagram",
	"two-sum",
	"group-anagrams",
	"top-k-frequent-elements",
	"valid-palindrome",
	"two-sum-ii-input-array-is-sorted",
	"3sum",
	"container-with-most-water",
	"longest-substring-without-repeating-characters",
	"longest-repeating-character-replacement",
	"minimum-window-substring",
	"valid-parentheses",
	"evaluate-reverse-polish-notation",
	"daily-temperatures",
	"binary-search",
	"search-in-rotated-sorted-array",
	"koko-eating-bananas",
	"invert-binary-tree",
	"maximum-depth-of-binary-tree",
	"lowest-common-ancestor-of-a-binary-search-tree",
	"binary-tree-level-order-traversal",
	"kth-largest-element-in-an-array",
	"find-median-from-data-stream",
	"number-of-islands",
	"clone-graph",
	"course-schedule-ii",
	"redundant-connection",
}

var blockBCompletedIDs = []string{
	"merge-intervals",
	"non-overlapping-intervals",
	"implement-trie-prefix-tree",
	"subsets",
	"combination-sum",
}

var supplementalCompletedIDs = []string{
	"lowest-common-ancestor-of-a-binary-tree",
}

var premiumProblemIDs = map[int]bool{
	252: true,
	253: true,
	261: true,
	269: true,
	271: true,
	286: true,
	323: true,
}

func main() {
	sections, err := loadCatalog()
	if err != nil {
		log.Fatal(err)
	}
	lists, err := loadProblemLists(sections)
	if err != nil {
		log.Fatal(err)
	}
	design, err := loadDesignChecklists()
	if err != nil {
		log.Fatal(err)
	}

	dataDir, err := appDataDir()
	if err != nil {
		log.Fatal(err)
	}

	store, err := openProgressStore(filepath.Join(dataDir, "progress.json"))
	if err != nil {
		log.Fatal(err)
	}
	focusIDs := problemIDsForList(sections, lists["focus70"].IDs)
	focus70AddedIDs := problemIDsForLeetCodeIDs(sections, []int{105, 297, 417, 212, 1143, 518, 253, 1584, 230, 377})
	if err := store.seedFocusStars(focusIDs, focus70AddedIDs); err != nil {
		log.Fatal(err)
	}

	templates, err := template.ParseFS(templateFiles, "templates/*.html")
	if err != nil {
		log.Fatal(err)
	}

	app := &application{sections: sections, lists: lists, design: design, store: store, templates: templates}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /static/app.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(appCSS)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /", app.home)
	mux.HandleFunc("GET /design", app.designHome)
	mux.HandleFunc("GET /print", app.printView)
	mux.HandleFunc("GET /print/all", app.printAll)
	mux.HandleFunc("GET /print/design", app.designPrint)
	mux.HandleFunc("GET /export", app.export)
	mux.HandleFunc("POST /problem/{id}/star", app.toggleStar)
	mux.HandleFunc("POST /problem/{id}/attempt", app.logProblemAttempt)
	mux.HandleFunc("POST /problem/{id}/reviewed", app.markProblemReviewed)
	mux.HandleFunc("POST /problem/", app.updateProblem)
	mux.HandleFunc("POST /design/{track}/{id}/attempt", app.logDesignAttempt)
	mux.HandleFunc("POST /design/{track}/{id}", app.updateDesignItem)
	mux.HandleFunc("POST /design/{track}/{id}/reviewed", app.markDesignReviewed)

	addr := os.Getenv("NC150_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	log.Printf("nc150 listening at http://%s (data: %s)", addr, store.path)
	log.Fatal(http.ListenAndServe(addr, securityHeaders(mux)))
}

type application struct {
	sections  []catalogSection
	lists     map[string]problemList
	design    []designChecklist
	store     *progressStore
	templates *template.Template
}

func (a *application) home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	a.render(w, "index.html", a.pageData(a.validListKey(r.URL.Query().Get("list")), false))
}

func (a *application) designHome(w http.ResponseWriter, r *http.Request) {
	a.render(w, "design.html", a.designData(r.URL.Query().Get("track")))
}

func (a *application) designPrint(w http.ResponseWriter, r *http.Request) {
	a.render(w, "design-print.html", a.designData(r.URL.Query().Get("track")))
}

func (a *application) printAll(w http.ResponseWriter, _ *http.Request) {
	a.render(w, "print.html", a.allPrepPrintData())
}

func (a *application) allPrepPrintData() pageData {
	data := a.pageData("nc150", false)
	progress := a.store.snapshot()
	if extra, ok := findProblem(a.sections, "combination-sum-iv"); ok {
		for i := range data.Sections {
			if data.Sections[i].Pattern == "1-D Dynamic Programming" {
				record := progress[extra.ID]
				status := effectiveStatus(record, time.Now())
				data.Sections[i].Problems = append(data.Sections[i].Problems, problemView{
					problem: extra, Pattern: data.Sections[i].Pattern, Status: status,
					Starred: record.Starred,
				})
				break
			}
		}
	}
	design := a.designData("all")
	for _, category := range design.Categories {
		view := sectionView{Pattern: category.Category}
		prefix := "H"
		printPattern := "HLD"
		if category.Items[0].Track == "lld" {
			prefix = "L"
			printPattern = "Go LLD"
		} else if category.Items[0].Track == "behavioral" {
			prefix = "B"
			printPattern = "Behavioral"
		}
		view.Pattern = printPattern
		for i, item := range category.Items {
			view.Problems = append(view.Problems, problemView{
				problem: problem{ID: item.ID, Name: item.Name, Difficulty: item.Difficulty, Supplemental: true},
				Pattern: printPattern, Status: item.Status, ListNumber: 0,
				Reference: fmt.Sprintf("%s%d", prefix, i+1),
			})
		}
		data.Sections = append(data.Sections, view)
	}
	data.ListKey = "nc150"
	data.ListName = "All prep"
	data.Compact = true
	data.PrintPages = makePrintPages(data.Sections, "nc150", false)
	return data
}

func (a *application) designData(track string) designPageData {
	if track != "lld" && track != "hld" && track != "behavioral" {
		track = "all"
	}
	data := designPageData{Track: track}
	switch track {
	case "lld":
		data.TrackName = "Go LLD"
	case "hld":
		data.TrackName = "HLD"
	case "behavioral":
		data.TrackName = "Behavioral"
	default:
		data.TrackName = "LLD + HLD + Behavioral"
	}
	progress := a.store.snapshot()
	for _, category := range a.design {
		if track != "all" && category.Track != track {
			continue
		}
		view := designCategoryView{Category: category.Category}
		for _, item := range category.Items {
			record := progress["design:"+item.ID]
			status := effectiveStatus(record, time.Now())
			nextReview := ""
			if record.NextReviewAt != nil {
				label := "Next "
				if status == "review" {
					label = "Due "
				}
				nextReview = label + record.NextReviewAt.Local().Format("Jan 2")
			}
			view.Items = append(view.Items, designItemView{
				ID: item.ID, Name: item.Name, Difficulty: item.Difficulty,
				Status: status, Track: category.Track, NextReview: nextReview,
				ReviewCount: record.ReviewCount, AttemptCount: record.AttemptCount,
				Due: status == "review", History: historyViews(record.History),
			})
			data.Total++
			switch status {
			case "solved":
				data.Solved++
			case "attempted":
				data.Attempted++
			case "review":
				data.Review++
			default:
				data.NotStarted++
			}
		}
		data.Categories = append(data.Categories, view)
	}
	if data.Total > 0 {
		data.Percent = data.Solved * 100 / data.Total
	}
	return data
}

func (a *application) updateDesignItem(w http.ResponseWriter, r *http.Request) {
	track, id := r.PathValue("track"), r.PathValue("id")
	if _, ok := a.findDesignItem(track, id); !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	status := r.FormValue("status")
	if !validStatuses[status] {
		http.Error(w, "invalid status", http.StatusBadRequest)
		return
	}
	if err := a.store.set("design:"+id, status); err != nil {
		log.Printf("save design progress: %v", err)
		http.Error(w, "could not save progress", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/design?track="+track+"#design-"+id, http.StatusSeeOther)
}

func (a *application) markDesignReviewed(w http.ResponseWriter, r *http.Request) {
	track, id := r.PathValue("track"), r.PathValue("id")
	if _, ok := a.findDesignItem(track, id); !ok {
		http.NotFound(w, r)
		return
	}
	if err := a.store.markReviewed("design:" + id); err != nil {
		log.Printf("save design review: %v", err)
		http.Error(w, "could not save review", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/design?track="+track+"#design-"+id, http.StatusSeeOther)
}

func (a *application) logDesignAttempt(w http.ResponseWriter, r *http.Request) {
	track, id := r.PathValue("track"), r.PathValue("id")
	if _, ok := a.findDesignItem(track, id); !ok {
		http.NotFound(w, r)
		return
	}
	if err := a.store.logAttempt("design:" + id); err != nil {
		log.Printf("save design attempt: %v", err)
		http.Error(w, "could not save attempt", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/design?track="+track+"#design-"+id, http.StatusSeeOther)
}

func (a *application) findDesignItem(track, id string) (designItem, bool) {
	for _, category := range a.design {
		if category.Track != track {
			continue
		}
		for _, item := range category.Items {
			if item.ID == id {
				return item, true
			}
		}
	}
	return designItem{}, false
}

func (a *application) printView(w http.ResponseWriter, r *http.Request) {
	reviewOnly := r.URL.Query().Get("view") == "review"
	data := a.pageData(a.validListKey(r.URL.Query().Get("list")), reviewOnly)
	if reviewOnly {
		data.PageTitle = "Review queue"
	}
	data.PrintPages = makePrintPages(data.Sections, data.ListKey, reviewOnly)
	a.render(w, "print.html", data)
}

func makePrintPages(sections []sectionView, listKey string, reviewOnly bool) []printPageView {
	if len(sections) == 0 {
		return nil
	}
	problems := make([]problemView, 0, 150)
	for _, section := range sections {
		problems = append(problems, section.Problems...)
	}
	pageCount := 1
	if listKey == "nc150" && !reviewOnly {
		pageCount = 2
	} else if len(problems) > 75 {
		pageCount = (len(problems) + 74) / 75
	}
	pageSize := (len(problems) + pageCount - 1) / pageCount
	pages := make([]printPageView, 0, pageCount)
	for start, pageNumber := 0, 1; start < len(problems); pageNumber++ {
		end := start + pageSize
		if end > len(problems) {
			end = len(problems)
		}
		pageProblems := problems[start:end]
		columnSize := (len(pageProblems) + 1) / 2
		left := makePrintRows(pageProblems[:columnSize])
		right := makePrintRows(pageProblems[columnSize:])
		pages = append(pages, printPageView{Number: pageNumber, Left: left, Right: right})
		start = end
	}
	return pages
}

func makePrintRows(problems []problemView) []printRow {
	rows := make([]printRow, 0, len(problems)+6)
	for start := 0; start < len(problems); {
		end := start + 1
		for end < len(problems) && problems[end].Pattern == problems[start].Pattern {
			end++
		}
		rows = append(rows, printRow{Pattern: problems[start].Pattern, IsPattern: true})
		for i := start; i < end; i++ {
			item := problems[i]
			rows = append(rows, printRow{
				Number:       item.ListNumber,
				Reference:    item.Reference,
				LeetCodeID:   item.LeetCodeID,
				Name:         item.Name,
				Difficulty:   item.Difficulty,
				Status:       item.Status,
				Pattern:      item.Pattern,
				Starred:      item.Starred,
				Supplemental: item.Supplemental,
			})
		}
		start = end
	}
	return rows
}

func (a *application) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := a.templates.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("render %s: %v", name, err)
	}
}

func (a *application) validListKey(key string) string {
	if key == "" {
		return "focus70"
	}
	if _, ok := a.lists[key]; !ok {
		return "focus70"
	}
	return key
}

func (a *application) pageData(listKey string, reviewOnly bool) pageData {
	listKey = a.validListKey(listKey)
	list := a.lists[listKey]
	data := pageData{
		ReviewOnly:     reviewOnly,
		PageTitle:      list.Name,
		ListKey:        listKey,
		ListName:       list.Name,
		UpdatedAtLabel: "No progress saved yet",
	}
	progress := a.store.snapshot()
	var lastUpdated time.Time
	visibleNumber := 0
	data.Sections = make([]sectionView, 0, len(a.sections))
	data.DifficultyStats = []difficultyStat{{Name: "Easy"}, {Name: "Medium"}, {Name: "Hard"}}

	for _, section := range a.sections {
		view := sectionView{ID: slug(section.Pattern), Pattern: section.Pattern}
		for _, p := range section.Problems {
			record := progress[p.ID]
			focusMember := a.store.focusMember(p.ID, a.lists["focus70"].IDs[p.LeetCodeID])
			inList := list.IDs[p.LeetCodeID]
			if listKey == "focus70" {
				inList = focusMember
			}
			if !inList {
				continue
			}
			visibleNumber++
			listNumber := visibleNumber
			if listKey == "nc150" {
				listNumber = p.Number
				if p.Supplemental {
					listNumber = 0
				}
			}
			status := effectiveStatus(record, time.Now())
			if record.UpdatedAt.After(lastUpdated) {
				lastUpdated = record.UpdatedAt
			}
			if reviewOnly && status != "review" {
				continue
			}
			nextReview := ""
			if record.NextReviewAt != nil {
				label := "Next "
				if status == "review" {
					label = "Due "
				}
				nextReview = label + record.NextReviewAt.Local().Format("Jan 2")
			}
			view.Problems = append(view.Problems, problemView{
				problem: p, Pattern: section.Pattern, Status: status, Starred: focusMember,
				ListKey: listKey, ListNumber: listNumber, NextReview: nextReview,
				ReviewCount: record.ReviewCount, AttemptCount: record.AttemptCount,
				Due: status == "review", History: historyViews(record.History),
			})
			counted := list.Counted[p.LeetCodeID]
			if listKey == "focus70" {
				counted = focusMember
			}
			if !counted {
				continue
			}
			data.Total++
			view.Total++
			switch status {
			case "solved":
				data.Solved++
				view.Solved++
			case "attempted":
				data.Attempted++
			case "review":
				data.Review++
			default:
				data.NotStarted++
			}
			for i := range data.DifficultyStats {
				if data.DifficultyStats[i].Name == p.Difficulty {
					data.DifficultyStats[i].Total++
					if status == "solved" {
						data.DifficultyStats[i].Solved++
					}
					break
				}
			}
		}
		if len(view.Problems) > 0 {
			if view.Total > 0 {
				view.Percent = view.Solved * 100 / view.Total
				if view.Solved == view.Total {
					data.CompleteTopics++
				}
				data.TopicNav = append(data.TopicNav, topicNavItem{
					ID: view.ID, Name: view.Pattern, Solved: view.Solved,
					Total: view.Total, Percent: view.Percent,
				})
			}
			data.Sections = append(data.Sections, view)
		}
	}
	if !lastUpdated.IsZero() {
		data.UpdatedAtLabel = lastUpdated.Local().Format("Jan 2, 2006 3:04 PM")
	} else if len(progress) > 0 {
		data.UpdatedAtLabel = "Pre-filled from your prep progress"
	}
	if data.Total > 0 {
		data.SolvedPercent = data.Solved * 100 / data.Total
	}
	for i := range data.DifficultyStats {
		if data.DifficultyStats[i].Total > 0 {
			data.DifficultyStats[i].Percent = data.DifficultyStats[i].Solved * 100 / data.DifficultyStats[i].Total
		}
	}
	return data
}

func historyViews(events []progressEvent) []historyView {
	start := 0
	if len(events) > 5 {
		start = len(events) - 5
	}
	views := make([]historyView, 0, len(events)-start)
	for _, event := range events[start:] {
		views = append(views, historyView{
			When:   event.At.Local().Format("Jan 2, 2006 3:04 PM"),
			Action: event.Action, From: event.From, To: event.To,
		})
	}
	return views
}
func (a *application) updateProblem(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/problem/")
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}
	if _, ok := findProblem(a.sections, id); !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	status := r.FormValue("status")
	if !validStatuses[status] {
		http.Error(w, "invalid status", http.StatusBadRequest)
		return
	}
	if err := a.store.set(id, status); err != nil {
		log.Printf("save progress: %v", err)
		http.Error(w, "could not save progress", http.StatusInternalServerError)
		return
	}
	listKey := a.validListKey(r.URL.Query().Get("list"))
	http.Redirect(w, r, "/?list="+listKey+"#problem-"+id, http.StatusSeeOther)
}

func (a *application) toggleStar(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := findProblem(a.sections, id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	wasFocused := a.store.focusMember(id, a.lists["focus70"].IDs[p.LeetCodeID])
	if err := a.store.setFocusMembership(id, !wasFocused); err != nil {
		log.Printf("save star: %v", err)
		http.Error(w, "could not save star", http.StatusInternalServerError)
		return
	}
	listKey := a.validListKey(r.URL.Query().Get("list"))
	if listKey == "focus70" && wasFocused {
		listKey = "nc150"
	}
	http.Redirect(w, r, "/?list="+listKey+"#problem-"+id, http.StatusSeeOther)
}

func (a *application) markProblemReviewed(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := findProblem(a.sections, id); !ok {
		http.NotFound(w, r)
		return
	}
	if err := a.store.markReviewed(id); err != nil {
		log.Printf("save review: %v", err)
		http.Error(w, "could not save review", http.StatusInternalServerError)
		return
	}
	listKey := a.validListKey(r.URL.Query().Get("list"))
	http.Redirect(w, r, "/?list="+listKey+"#problem-"+id, http.StatusSeeOther)
}

func (a *application) logProblemAttempt(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := findProblem(a.sections, id); !ok {
		http.NotFound(w, r)
		return
	}
	if err := a.store.logAttempt(id); err != nil {
		log.Printf("save attempt: %v", err)
		http.Error(w, "could not save attempt", http.StatusInternalServerError)
		return
	}
	listKey := a.validListKey(r.URL.Query().Get("list"))
	http.Redirect(w, r, "/?list="+listKey+"#problem-"+id, http.StatusSeeOther)
}

func (a *application) export(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="nc150-progress.json"`)
	_ = json.NewEncoder(w).Encode(progressFile{
		Version: 4, DefaultsApplied: true, FocusStarsApplied: true, FocusStarsVersion: 2,
		FocusOverrides: a.store.focusOverrideSnapshot(), Progress: a.store.snapshot(),
	})
}

func loadCatalog() ([]catalogSection, error) {
	var sections []catalogSection
	if err := json.Unmarshal(catalogJSON, &sections); err != nil {
		return nil, fmt.Errorf("load problem catalog: %w", err)
	}
	var leetcodeIDs map[string]int
	if err := json.Unmarshal(leetcodeIDsJSON, &leetcodeIDs); err != nil {
		return nil, fmt.Errorf("load LeetCode IDs: %w", err)
	}
	seen := make(map[string]bool)
	count := 0
	for i := range sections {
		for j := range sections[i].Problems {
			p := &sections[i].Problems[j]
			p.ID = slug(p.Name)
			if p.ID == "" || seen[p.ID] {
				return nil, fmt.Errorf("problem names must produce unique IDs: %q", p.Name)
			}
			leetcodeID, ok := leetcodeIDs[p.Name]
			if !ok || leetcodeID <= 0 {
				return nil, fmt.Errorf("missing LeetCode ID for %q", p.Name)
			}
			seen[p.ID] = true
			count++
			p.Number = count
			p.LeetCodeID = leetcodeID
		}
	}
	if count != 150 {
		return nil, fmt.Errorf("expected 150 problems in catalog; found %d", count)
	}
	if len(leetcodeIDs) != count {
		return nil, fmt.Errorf("expected %d LeetCode IDs; found %d", count, len(leetcodeIDs))
	}
	extra := problem{
		ID:           slug("Lowest Common Ancestor of a Binary Tree"),
		LeetCodeID:   236,
		Name:         "Lowest Common Ancestor of a Binary Tree",
		Difficulty:   "Medium",
		Supplemental: true,
	}
	for i := range sections {
		if sections[i].Pattern == "Trees" {
			sections[i].Problems = append(sections[i].Problems, extra)
			break
		}
	}
	combinationSumIV := problem{
		ID:           slug("Combination Sum IV"),
		LeetCodeID:   377,
		Name:         "Combination Sum IV",
		Difficulty:   "Medium",
		Supplemental: true,
	}
	for i := range sections {
		if sections[i].Pattern == "1-D Dynamic Programming" {
			sections[i].Problems = append(sections[i].Problems, combinationSumIV)
			break
		}
	}
	for i := range sections {
		for j := range sections[i].Problems {
			p := &sections[i].Problems[j]
			if p.ID == "" {
				p.ID = slug(p.Name)
			}
			p.LeetCodeURL = "https://leetcode.com/problems/" + leetcodeSlug(p.Name) + "/"
			p.CommunityURL = fmt.Sprintf("https://walkccc.me/LeetCode/problems/%d/", p.LeetCodeID)
			p.Premium = premiumProblemIDs[p.LeetCodeID]
		}
	}
	return sections, nil
}

func leetcodeSlug(name string) string {
	if name == "Pow(x, n)" {
		return "powx-n"
	}
	return slug(name)
}

func loadProblemLists(sections []catalogSection) (map[string]problemList, error) {
	var configured map[string][]int
	if err := json.Unmarshal(practiceListsJSON, &configured); err != nil {
		return nil, fmt.Errorf("load practice lists: %w", err)
	}
	known := make(map[int]bool)
	for _, section := range sections {
		for _, p := range section.Problems {
			known[p.LeetCodeID] = true
		}
	}
	result := map[string]problemList{
		"nc150":   {Name: "nc150", IDs: make(map[int]bool), Counted: make(map[int]bool)},
		"b75":     {Name: "Blind 75", IDs: make(map[int]bool), Counted: make(map[int]bool)},
		"focus70": {Name: "Focus 70", IDs: make(map[int]bool), Counted: make(map[int]bool)},
	}
	for _, section := range sections {
		for _, p := range section.Problems {
			if !p.Supplemental {
				list := result["nc150"]
				list.IDs[p.LeetCodeID] = true
				list.Counted[p.LeetCodeID] = true
				result["nc150"] = list
			} else if p.LeetCodeID == 236 {
				list := result["nc150"]
				list.IDs[p.LeetCodeID] = true
				result["nc150"] = list
			}
		}
	}
	for key, want := range map[string]int{"b75": 75, "focus70": 70} {
		ids, ok := configured[key]
		if !ok || len(ids) != want {
			return nil, fmt.Errorf("%s list must contain exactly %d problems", key, want)
		}
		list := result[key]
		for _, id := range ids {
			if !known[id] {
				return nil, fmt.Errorf("%s references unknown LeetCode problem %d", key, id)
			}
			if list.IDs[id] {
				return nil, fmt.Errorf("%s contains duplicate LeetCode problem %d", key, id)
			}
			list.IDs[id] = true
			list.Counted[id] = true
		}
		result[key] = list
	}
	return result, nil
}

func problemIDsForList(sections []catalogSection, ids map[int]bool) []string {
	var result []string
	for _, section := range sections {
		for _, p := range section.Problems {
			if ids[p.LeetCodeID] {
				result = append(result, p.ID)
			}
		}
	}
	return result
}

func problemIDsForLeetCodeIDs(sections []catalogSection, ids []int) []string {
	selected := make(map[int]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	return problemIDsForList(sections, selected)
}

func loadDesignChecklists() ([]designChecklist, error) {
	var checklists []designChecklist
	if err := json.Unmarshal(designChecklistsJSON, &checklists); err != nil {
		return nil, fmt.Errorf("load design checklists: %w", err)
	}
	seen := make(map[string]bool)
	trackCounts := map[string]int{"lld": 0, "hld": 0, "behavioral": 0}
	for i := range checklists {
		category := &checklists[i]
		if category.Track != "lld" && category.Track != "hld" && category.Track != "behavioral" {
			return nil, fmt.Errorf("unknown design track %q", category.Track)
		}
		for j := range category.Items {
			item := &category.Items[j]
			item.ID = slug(category.Track + " " + item.Name)
			if item.ID == "" || seen[item.ID] {
				return nil, fmt.Errorf("duplicate or empty design item ID for %q", item.Name)
			}
			if item.Difficulty != "Easy" && item.Difficulty != "Medium" && item.Difficulty != "Hard" {
				return nil, fmt.Errorf("invalid difficulty %q for design item %q", item.Difficulty, item.Name)
			}
			seen[item.ID] = true
			trackCounts[category.Track]++
		}
	}
	if trackCounts["lld"] != 5 || trackCounts["hld"] != 8 || trackCounts["behavioral"] != 7 {
		return nil, fmt.Errorf("expected 5 LLD, 8 HLD, and 7 behavioral items; found %d, %d, and %d", trackCounts["lld"], trackCounts["hld"], trackCounts["behavioral"])
	}
	return checklists, nil
}

func slug(value string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(value) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			lastDash = false
		} else if b.Len() > 0 && !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func findProblem(sections []catalogSection, id string) (problem, bool) {
	for _, section := range sections {
		for _, p := range section.Problems {
			if p.ID == id {
				return p, true
			}
		}
	}
	return problem{}, false
}

func appDataDir() (string, error) {
	if dir := os.Getenv("NC150_DATA_DIR"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(home, ".local", "share", "nc150"), nil
}

func openProgressStore(path string) (*progressStore, error) {
	store := &progressStore{path: path, entries: make(map[string]progressRecord), focusOverrides: make(map[string]bool)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := store.seedInitialProgress(); err != nil {
			return nil, err
		}
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read progress file: %w", err)
	}
	var saved progressFile
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("parse progress file %s: %w", path, err)
	}
	for id, record := range saved.Progress {
		if validStatuses[record.Status] {
			store.entries[id] = record
		}
	}
	for id, included := range saved.FocusOverrides {
		store.focusOverrides[id] = included
	}
	store.defaultsApplied = saved.DefaultsApplied
	store.focusStarsApplied = saved.FocusStarsApplied
	store.focusStarsVersion = saved.FocusStarsVersion
	if store.focusStarsVersion == 0 && store.focusStarsApplied {
		store.focusStarsVersion = 1
	}
	if err := store.seedInitialProgress(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *progressStore) seedFocusStars(allIDs, addedIDs []string) error {
	if s.focusStarsVersion >= 2 {
		return nil
	}
	ids := allIDs
	if s.focusStarsVersion == 1 {
		ids = addedIDs
	}
	for _, id := range ids {
		if included, overridden := s.focusOverrides[id]; overridden && !included {
			continue
		}
		record := s.entries[id]
		if record.Status == "" {
			record.Status = "new"
		}
		record.Starred = true
		s.entries[id] = record
	}
	s.focusStarsApplied = true
	s.focusStarsVersion = 2
	return s.persistLocked()
}

func (s *progressStore) seedInitialProgress() error {
	if s.defaultsApplied {
		return nil
	}
	for _, id := range coreCompletedIDs {
		record := s.entries[id]
		record.Status = "solved"
		s.entries[id] = record
	}
	for _, id := range blockBCompletedIDs {
		record := s.entries[id]
		record.Status = "solved"
		record.Starred = true
		s.entries[id] = record
	}
	for _, id := range supplementalCompletedIDs {
		record := s.entries[id]
		record.Status = "solved"
		s.entries[id] = record
	}
	s.defaultsApplied = true
	return s.persistLocked()
}

func (s *progressStore) snapshot() map[string]progressRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	copy := make(map[string]progressRecord, len(s.entries))
	for id, record := range s.entries {
		copy[id] = record
	}
	return copy
}

func (s *progressStore) set(id, status string) error {
	return s.updateStatus(id, status, false)
}

func (s *progressStore) markReviewed(id string) error {
	return s.updateStatus(id, "solved", true)
}

func (s *progressStore) updateStatus(id, status string, reviewed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, existed := s.entries[id]
	updated := previous
	if updated.Status == "" {
		updated.Status = "new"
	}
	now := time.Now().UTC()
	oldEffective := effectiveStatus(previous, now)
	completedReview := reviewed || (status == "solved" && oldEffective == "review")
	if completedReview {
		updated.ReviewCount++
		updated.Status = "solved"
		updated.NextReviewAt = nextReviewTime(now, updated.ReviewCount)
		updated.History = appendHistory(updated.History, progressEvent{At: now, Action: "Reviewed", From: oldEffective, To: "solved"})
	} else {
		if status != updated.Status {
			updated.History = appendHistory(updated.History, progressEvent{At: now, Action: "Status", From: oldEffective, To: status})
		}
		updated.Status = status
		switch status {
		case "solved":
			if previous.Status != "solved" && updated.NextReviewAt == nil {
				updated.NextReviewAt = nextReviewTime(now, 0)
			}
		case "review":
			due := now
			updated.NextReviewAt = &due
		case "new", "attempted":
			updated.NextReviewAt = nil
		}
	}
	updated.UpdatedAt = now
	s.entries[id] = updated
	if err := s.persistLocked(); err != nil {
		if existed {
			s.entries[id] = previous
		} else {
			delete(s.entries, id)
		}
		return err
	}
	return nil
}

func (s *progressStore) logAttempt(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, existed := s.entries[id]
	updated := previous
	if updated.Status == "" {
		updated.Status = "new"
	}
	now := time.Now().UTC()
	from := effectiveStatus(previous, now)
	if updated.Status == "new" {
		updated.Status = "attempted"
	}
	updated.AttemptCount++
	updated.UpdatedAt = now
	updated.History = appendHistory(updated.History, progressEvent{At: now, Action: "Attempt", From: from, To: updated.Status})
	s.entries[id] = updated
	if err := s.persistLocked(); err != nil {
		if existed {
			s.entries[id] = previous
		} else {
			delete(s.entries, id)
		}
		return err
	}
	return nil
}

func effectiveStatus(record progressRecord, now time.Time) string {
	status := record.Status
	if !validStatuses[status] {
		status = "new"
	}
	if status == "solved" && record.NextReviewAt != nil && !record.NextReviewAt.After(now) {
		return "review"
	}
	return status
}

func nextReviewTime(now time.Time, completedReviews int) *time.Time {
	intervals := []time.Duration{24 * time.Hour, 3 * 24 * time.Hour, 7 * 24 * time.Hour, 14 * 24 * time.Hour, 30 * 24 * time.Hour}
	index := completedReviews
	if index >= len(intervals) {
		index = len(intervals) - 1
	}
	due := now.Add(intervals[index])
	return &due
}

func appendHistory(history []progressEvent, event progressEvent) []progressEvent {
	history = append(history, event)
	if len(history) > 100 {
		history = append([]progressEvent(nil), history[len(history)-100:]...)
	}
	return history
}

func (s *progressStore) focusMember(id string, defaultIncluded bool) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if value, ok := s.focusOverrides[id]; ok {
		return value
	}
	if record, ok := s.entries[id]; ok && record.Starred {
		return true
	}
	return defaultIncluded
}

func (s *progressStore) focusOverrideSnapshot() map[string]bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	copy := make(map[string]bool, len(s.focusOverrides))
	for id, included := range s.focusOverrides {
		copy[id] = included
	}
	return copy
}

func (s *progressStore) setFocusMembership(id string, included bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, existed := s.entries[id]
	previousOverride, hadOverride := s.focusOverrides[id]
	updated := previous
	if updated.Status == "" {
		updated.Status = "new"
	}
	updated.Starred = included
	updated.UpdatedAt = time.Now().UTC()
	s.entries[id] = updated
	s.focusOverrides[id] = included
	if err := s.persistLocked(); err != nil {
		if existed {
			s.entries[id] = previous
		} else {
			delete(s.entries, id)
		}
		if hadOverride {
			s.focusOverrides[id] = previousOverride
		} else {
			delete(s.focusOverrides, id)
		}
		return err
	}
	return nil
}

func (s *progressStore) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	body, err := json.MarshalIndent(progressFile{Version: 4, DefaultsApplied: s.defaultsApplied, FocusStarsApplied: s.focusStarsApplied, FocusStarsVersion: s.focusStarsVersion, FocusOverrides: s.focusOverrides, Progress: s.entries}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode progress: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".progress-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary progress file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write progress: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync progress: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close progress: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace progress file: %w", err)
	}
	return nil
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
