package main

import (
	"net/url"
	"sort"
	"time"
)

type calEvent struct {
	JobID    int
	Company  string
	Title    string
	Status   string
	Round    string
	Location string
	At       time.Time
}

type calDay struct {
	Date    time.Time
	InMonth bool
	Today   bool
	Events  []calEvent
}

type calendar struct {
	Month    time.Time
	Weeks    [][]calDay
	PrevURL  string
	NextURL  string
	TodayURL string
	Upcoming []calEvent
}

// allInterviews flattens every job's interviews into calendar events, sorted by time.
func allInterviews(jobs []Job) []calEvent {
	var evs []calEvent
	for _, j := range jobs {
		for _, iv := range j.Interviews {
			evs = append(evs, calEvent{
				JobID: j.ID, Company: j.Company, Title: j.Title, Status: j.Status,
				Round: iv.Round, Location: iv.Location, At: iv.At,
			})
		}
	}
	sort.Slice(evs, func(a, b int) bool { return evs[a].At.Before(evs[b].At) })
	return evs
}

// buildCalendar lays out a Sunday-first month grid for the given "YYYY-MM"
// (current month if empty or invalid). params are preserved in nav links.
func buildCalendar(monthParam string, jobs []Job, params url.Values) calendar {
	now := time.Now()
	month, err := time.ParseInLocation("2006-01", monthParam, time.Local)
	if err != nil {
		month = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	}

	evs := allInterviews(jobs)
	byDay := map[string][]calEvent{}
	for _, e := range evs {
		k := e.At.Format("2006-01-02")
		byDay[k] = append(byDay[k], e)
	}

	cal := calendar{Month: month}
	todayKey := now.Format("2006-01-02")
	day := month.AddDate(0, 0, -int(month.Weekday()))
	for {
		week := make([]calDay, 7)
		for i := range week {
			k := day.Format("2006-01-02")
			week[i] = calDay{Date: day, InMonth: day.Month() == month.Month(), Today: k == todayKey, Events: byDay[k]}
			day = day.AddDate(0, 0, 1)
		}
		cal.Weeks = append(cal.Weeks, week)
		if day.Month() != month.Month() {
			break
		}
	}

	link := func(m string) string {
		v := url.Values{}
		for k, vals := range params {
			v[k] = vals
		}
		if m == "" {
			v.Del("month")
		} else {
			v.Set("month", m)
		}
		if len(v) == 0 {
			return "/#calendar"
		}
		return "/?" + v.Encode() + "#calendar"
	}
	cal.PrevURL = link(month.AddDate(0, -1, 0).Format("2006-01"))
	cal.NextURL = link(month.AddDate(0, 1, 0).Format("2006-01"))
	cal.TodayURL = link("")

	for _, e := range evs {
		if !e.At.Before(now) {
			cal.Upcoming = append(cal.Upcoming, e)
			if len(cal.Upcoming) == 5 {
				break
			}
		}
	}
	return cal
}
