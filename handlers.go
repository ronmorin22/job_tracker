package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxResumeSize = 10 << 20 // 10 MB

var allowedResumeExts = []string{".pdf", ".doc", ".docx", ".txt", ".md", ".rtf", ".odt"}

func itoa(n int) string { return strconv.Itoa(n) }

type dashboardData struct {
	Jobs         []Job
	Total        int
	Counts       map[string]int
	Statuses     []string
	Filter       string
	Query        string
	ThisWeek     int
	ResponseRate int
	Calendar     calendar
}

type formData struct {
	Job    Job
	IsNew  bool
	Errors []string
}

func (a *App) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.tmpl.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("render %s: %v", name, err)
	}
}

func (a *App) dashboard(w http.ResponseWriter, r *http.Request) {
	all := a.store.List()
	filter := r.URL.Query().Get("status")
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	d := dashboardData{Counts: map[string]int{}, Statuses: Statuses, Filter: filter, Query: query, Total: len(all)}
	weekAgo := time.Now().AddDate(0, 0, -7)
	responded := 0
	for _, j := range all {
		d.Counts[j.Status]++
		if j.DateApplied.After(weekAgo) {
			d.ThisWeek++
		}
		if j.Status == "Interviewing" || j.Status == "Offer" {
			responded++
		}
		if filter != "" && j.Status != filter {
			continue
		}
		if query != "" {
			q := strings.ToLower(query)
			if !strings.Contains(strings.ToLower(j.Company), q) && !strings.Contains(strings.ToLower(j.Title), q) {
				continue
			}
		}
		d.Jobs = append(d.Jobs, j)
	}
	if d.Total > 0 {
		d.ResponseRate = responded * 100 / d.Total
	}
	params := url.Values{}
	if filter != "" {
		params.Set("status", filter)
	}
	if query != "" {
		params.Set("q", query)
	}
	d.Calendar = buildCalendar(r.URL.Query().Get("month"), all, params)
	a.render(w, "dashboard.html", d)
}

func (a *App) newJob(w http.ResponseWriter, r *http.Request) {
	a.render(w, "form.html", formData{IsNew: true, Job: Job{DateApplied: time.Now(), Status: "Applied"}})
}

func (a *App) editJob(w http.ResponseWriter, r *http.Request) {
	j, ok := a.lookup(w, r)
	if !ok {
		return
	}
	a.render(w, "form.html", formData{Job: j})
}

func (a *App) createJob(w http.ResponseWriter, r *http.Request) {
	j, errs := parseJobForm(r)
	if len(errs) > 0 {
		w.WriteHeader(http.StatusUnprocessableEntity)
		a.render(w, "form.html", formData{Job: j, IsNew: true, Errors: errs})
		return
	}
	created, err := a.store.Create(j)
	if err != nil {
		http.Error(w, "could not save job: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := a.saveResume(r, &created); err != nil {
		a.store.Delete(created.ID)
		w.WriteHeader(http.StatusUnprocessableEntity)
		a.render(w, "form.html", formData{Job: j, IsNew: true, Errors: []string{err.Error()}})
		return
	}
	if created.ResumeFile != "" {
		if err := a.store.Update(created); err != nil {
			http.Error(w, "could not save job: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) updateJob(w http.ResponseWriter, r *http.Request) {
	existing, ok := a.lookup(w, r)
	if !ok {
		return
	}
	j, errs := parseJobForm(r)
	j.ID = existing.ID
	j.ResumeFile, j.ResumeName = existing.ResumeFile, existing.ResumeName
	if len(errs) > 0 {
		w.WriteHeader(http.StatusUnprocessableEntity)
		a.render(w, "form.html", formData{Job: j, Errors: errs})
		return
	}
	if r.FormValue("remove_resume") == "on" {
		a.removeResumeFile(j.ResumeFile)
		j.ResumeFile, j.ResumeName = "", ""
	}
	if err := a.saveResume(r, &j); err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		a.render(w, "form.html", formData{Job: j, Errors: []string{err.Error()}})
		return
	}
	if err := a.store.Update(j); err != nil {
		http.Error(w, "could not save job: "+err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) deleteJob(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	j, err := a.store.Delete(id)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.removeResumeFile(j.ResumeFile)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) downloadResume(w http.ResponseWriter, r *http.Request) {
	j, ok := a.lookup(w, r)
	if !ok {
		return
	}
	if j.ResumeFile == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(a.resumeDir, filepath.Base(j.ResumeFile)))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	disposition := "attachment"
	if r.URL.Query().Get("view") == "1" {
		disposition = "inline"
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": j.ResumeName}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, j.ResumeName, info.ModTime(), f)
}

// setTheme saves the theme picked in the top bar, then returns to the page the user was on.
func (a *App) setTheme(w http.ResponseWriter, r *http.Request) {
	if err := a.conf.SetTheme(r.FormValue("theme")); err != nil {
		log.Printf("set theme: %v", err)
		http.Error(w, "could not change theme: "+err.Error(), http.StatusBadRequest)
		return
	}
	back := "/"
	if ref, err := url.Parse(r.Referer()); err == nil && ref.Host == r.Host && strings.HasPrefix(ref.Path, "/") {
		back = ref.RequestURI()
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}

// quitApp stops the app when it runs in the browser (there's no window to close).
func (a *App) quitApp(w http.ResponseWriter, r *http.Request) {
	a.render(w, "quit.html", nil)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go func() {
		time.Sleep(300 * time.Millisecond) // let the page reach the browser
		a.quit()
	}()
}

// lookup loads the job named by the {id} path value, writing a 404 if missing.
func (a *App) lookup(w http.ResponseWriter, r *http.Request) (Job, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return Job{}, false
	}
	j, err := a.store.Get(id)
	if err != nil {
		http.NotFound(w, r)
		return Job{}, false
	}
	return j, true
}

func parseJobForm(r *http.Request) (Job, []string) {
	if err := r.ParseMultipartForm(maxResumeSize); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return Job{}, []string{"could not read form: " + err.Error()}
	}
	j := Job{
		Company: strings.TrimSpace(r.FormValue("company")),
		Title:   strings.TrimSpace(r.FormValue("title")),
		URL:     strings.TrimSpace(r.FormValue("url")),
		Status:  r.FormValue("status"),
		Notes:   strings.TrimSpace(r.FormValue("notes")),
	}
	var errs []string
	if j.Company == "" {
		errs = append(errs, "Company is required.")
	}
	if j.Title == "" {
		errs = append(errs, "Job title is required.")
	}
	if j.URL != "" {
		u, err := url.Parse(j.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, "Job link must be a full http:// or https:// URL.")
		}
	}
	if !slices.Contains(Statuses, j.Status) {
		j.Status = "Applied"
	}
	d, err := time.ParseInLocation("2006-01-02", r.FormValue("date_applied"), time.Local)
	if err != nil {
		errs = append(errs, "Date applied must be a valid date.")
		d = time.Now()
	}
	j.DateApplied = d

	// Interview rows arrive as parallel arrays; rows with no date are ignored.
	ats := r.Form["interview_at"]
	rounds := r.Form["interview_round"]
	locs := r.Form["interview_location"]
	at := func(s []string, i int) string {
		if i < len(s) {
			return strings.TrimSpace(s[i])
		}
		return ""
	}
	for i := range ats {
		raw := at(ats, i)
		if raw == "" {
			continue
		}
		t, err := time.ParseInLocation("2006-01-02T15:04", raw, time.Local)
		if err != nil {
			errs = append(errs, fmt.Sprintf("Interview %d has an invalid date/time.", i+1))
			continue
		}
		j.Interviews = append(j.Interviews, Interview{At: t, Round: at(rounds, i), Location: at(locs, i)})
	}
	sort.Slice(j.Interviews, func(a, b int) bool { return j.Interviews[a].At.Before(j.Interviews[b].At) })
	return j, errs
}

// saveResume stores an uploaded resume (if any) for j, replacing the previous one.
func (a *App) saveResume(r *http.Request, j *Job) error {
	file, header, err := r.FormFile("resume")
	if errors.Is(err, http.ErrMissingFile) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("could not read resume upload: %w", err)
	}
	defer file.Close()
	if header.Size > maxResumeSize {
		return fmt.Errorf("resume is larger than %d MB", maxResumeSize>>20)
	}
	orig := filepath.Base(header.Filename)
	ext := strings.ToLower(filepath.Ext(orig))
	if !slices.Contains(allowedResumeExts, ext) {
		return fmt.Errorf("resume must be one of: %s", strings.Join(allowedResumeExts, ", "))
	}

	stored := fmt.Sprintf("job-%d-%d%s", j.ID, time.Now().UnixNano(), ext)
	dst, err := os.Create(filepath.Join(a.resumeDir, stored))
	if err != nil {
		return fmt.Errorf("could not store resume: %w", err)
	}
	if _, err := io.Copy(dst, io.LimitReader(file, maxResumeSize+1)); err != nil {
		dst.Close()
		os.Remove(dst.Name())
		return fmt.Errorf("could not store resume: %w", err)
	}
	if err := dst.Close(); err != nil {
		return fmt.Errorf("could not store resume: %w", err)
	}

	a.removeResumeFile(j.ResumeFile)
	j.ResumeFile, j.ResumeName = stored, orig
	return nil
}

func (a *App) removeResumeFile(name string) {
	if name == "" {
		return
	}
	if err := os.Remove(filepath.Join(a.resumeDir, filepath.Base(name))); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("remove resume %s: %v", name, err)
	}
}
