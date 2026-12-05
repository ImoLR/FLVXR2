package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/go-gost/x/phoneaccess/client"
)

type apiResp struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func post(url, jwt string, body interface{}) (json.RawMessage, error) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(b))
	req.Header.Set("Authorization", jwt)
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var r apiResp
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("bad reply %q", string(raw))
	}
	if r.Code != 0 {
		return nil, fmt.Errorf("%s", r.Msg)
	}
	return r.Data, nil
}

// panelPhone is the lab phone: the App's plan / port-busy flow driven by the
// panel API, the engine = package client.
func panelPhone(args []string) {
	fs := flag.NewFlagSet("panel", flag.ExitOnError)
	base := fs.String("url", "http://127.0.0.1:18961", "panel base URL")
	jwt := fs.String("jwt", "", "user token (Authorization)")
	device := fs.String("device", "lab-phone-0123456789", "device id")
	name := fs.String("name", "lab phone", "device name")
	state := fs.String("state", "127.0.0.1:18969", "state endpoint")
	refresh := fs.Duration("refresh", 20*time.Second, "plan refresh (the App page load)")
	warm := fs.Bool("warm", true, "转发预热")
	fs.Parse(args)
	if *jwt == "" {
		*jwt = strings.TrimSpace(os.Getenv("LAB_JWT"))
	}
	c := client.New(client.Options{Warm: *warm})
	var mu sync.Mutex
	var cur client.Plan
	reported := map[string]bool{}
	apply := func(raw json.RawMessage) {
		var p client.Plan
		if err := json.Unmarshal(raw, &p); err != nil {
			fmt.Println("plan:", err)
			return
		}
		mu.Lock()
		cur = p
		mu.Unlock()
		c.Apply(p)
	}
	fetch := func() {
		raw, err := post(*base+"/api/v1/phone-local/plan", *jwt, map[string]string{"deviceId": *device, "deviceName": *name})
		if err != nil {
			fmt.Println("plan:", err)
			return
		}
		apply(raw)
	}
	busy := func() {
		for _, f := range c.State().Forwards {
			key := fmt.Sprintf("%d:%d", f.ForwardID, f.LocalPort)
			if !f.Busy || reported[key] {
				continue
			}
			reported[key] = true
			raw, err := post(*base+"/api/v1/phone-local/port-busy", *jwt, map[string]interface{}{"deviceId": *device, "deviceName": *name,
				"forwardId": f.ForwardID, "port": f.LocalPort})
			if err != nil {
				fmt.Println("port-busy:", err)
				continue
			}
			var r struct {
				Moved bool            `json:"moved"`
				Port  int             `json:"port"`
				Plan  json.RawMessage `json:"plan"`
			}
			_ = json.Unmarshal(raw, &r)
			fmt.Printf("port-busy: forward %d port %d → %d (moved %v)\n", f.ForwardID, f.LocalPort, r.Port, r.Moved)
			apply(r.Plan)
		}
	}
	fetch()
	mux := http.NewServeMux()
	mux.HandleFunc("/state", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		p := cur
		mu.Unlock()
		json.NewEncoder(w).Encode(map[string]interface{}{"local": c.State(), "plan": p})
	})
	mux.HandleFunc("/sleep", func(w http.ResponseWriter, _ *http.Request) { c.Sleep(); fmt.Fprintln(w, "ok") })
	mux.HandleFunc("/wake", func(w http.ResponseWriter, _ *http.Request) { c.Wake(); fmt.Fprintln(w, "ok") })
	mux.HandleFunc("/net", func(w http.ResponseWriter, _ *http.Request) { c.NetworkChanged(); fmt.Fprintln(w, "ok") })
	mux.HandleFunc("/refresh", func(w http.ResponseWriter, _ *http.Request) { fetch(); busy(); fmt.Fprintln(w, "ok") })
	mux.HandleFunc("/warm", func(w http.ResponseWriter, r *http.Request) {
		c.SetWarm(r.URL.Query().Get("on") != "0")
		fmt.Fprintln(w, "ok")
	})
	go http.ListenAndServe(*state, mux)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	t := time.NewTicker(*refresh)
	b := time.NewTicker(2 * time.Second)
	for {
		select {
		case <-sig:
			c.Close()
			return
		case <-t.C:
			fetch()
		case <-b.C:
			busy()
		}
	}
}
