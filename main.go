package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

// runningVersion asks the Control Center that is already running which version it is.
// Something else on the port gives "999", so it is never closed.
func runningVersion() string {
	var v struct {
		Version   string `json:"version"`
		NeedSetup *bool  `json:"needSetup"`
	}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/setup", port))
	if err != nil {
		return "999"
	}
	defer resp.Body.Close()
	if json.NewDecoder(resp.Body).Decode(&v) != nil || v.Version == "" || v.NeedSetup == nil {
		return "999"
	}
	return v.Version
}

func main() {
	cleanupOldUpdate()
	quiet := len(os.Args) > 1 && os.Args[1] == "--hidden"
	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil && newerVersion(appVersion, runningVersion()) {
		if takeOver() {
			return
		}
		for i := 0; i < 10 && err != nil; i++ {
			time.Sleep(500 * time.Millisecond)
			ln, err = net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
		}
	}
	if err != nil {
		// already running: just open the page
		if !quiet {
			openBrowser(fmt.Sprintf("http://localhost:%d/", port))
		}
		return
	}
	s := &Server{}
	s.load()
	s.projects.load()
	s.event("info", "Control Center started")
	runAtLogin()
	go s.watch()
	if !quiet {
		go func() { time.Sleep(500 * time.Millisecond); openBrowser(fmt.Sprintf("http://localhost:%d/", port)) }()
	}
	srv := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second}
	srv.Serve(ln)
}
