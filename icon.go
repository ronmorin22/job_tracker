package main

import (
	"net/http"

	"job_tracker/internal/appicon"
)

func serveIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=86400")
	w.Write(appicon.PNG())
}
