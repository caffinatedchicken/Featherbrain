package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type Server struct {
	ID       int       `json:"id"`
	Name     string    `json:"name"`
	Addr     string    `json:"addr"`
	State    string    `json:"state"` // "", "oppe", "nede"
	Fails    int       `json:"fails"`
	Detail   string    `json:"detail"`
	Checked  time.Time `json:"checked"`
	Since    time.Time `json:"since"`
	Expires  time.Time `json:"expires"`
	CertWarn time.Time `json:"certWarn"`
}

type Reminder struct {
	ID     int       `json:"id"`
	Text   string    `json:"text"`
	At     time.Time `json:"at"`
	Repeat string    `json:"repeat"`
}

type Point struct {
	At    time.Time `json:"at"`
	Price float64   `json:"price"`
}

type Item struct {
	ID       int       `json:"id"`
	Name     string    `json:"name"`
	URL      string    `json:"url"`
	Target   float64   `json:"target"`
	Currency string    `json:"currency"`
	History  []Point   `json:"history"`
	Checked  time.Time `json:"checked"`
	Fails    int       `json:"fails"`
	Detail   string    `json:"detail"`
	Told     float64   `json:"told"` // last price we told about
}

type Note struct {
	ID    int       `json:"id"`
	At    time.Time `json:"at"`
	Kind  string    `json:"kind"`
	Text  string    `json:"text"`
	URL   string    `json:"url,omitempty"`
	Level string    `json:"level,omitempty"`
	Seen  bool      `json:"seen"`
	// Nudged: an unseen reminder gets one more sound, never two.
	Nudged bool `json:"nudged"`
}

type Settings struct {
	Morning bool   `json:"morning"`
	Hour    int    `json:"hour"`
	Ntfy    string `json:"ntfy"`
	Proxy   string `json:"proxy"`
	Sound   bool   `json:"sound"`
	Popup   bool   `json:"popup"`
	Volume  int    `json:"volume"`
}

type State struct {
	Next      int        `json:"next"`
	Servers   []Server   `json:"servers"`
	Reminders []Reminder `json:"reminders"`
	Items     []Item     `json:"items"`
	Feeds     []Feed     `json:"feeds"`
	Notes     []Note     `json:"notes"`
	Settings  Settings   `json:"settings"`
	LastBrief string     `json:"lastBrief"`
}

func dataPath() string {
	if exe, e := os.Executable(); e == nil {
		p := filepath.Join(filepath.Dir(exe), "igor-data.json")
		if f, e := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0600); e == nil {
			f.Close()
			return p
		}
	}
	d, e := os.UserConfigDir()
	if e != nil {
		d = "."
	}
	d = filepath.Join(d, "FeatherBrain")
	os.MkdirAll(d, 0700)
	return filepath.Join(d, "igor-data.json")
}

func load(path string) (State, error) {
	s := State{Next: 1, Settings: Settings{Morning: true, Hour: 9, Sound: true, Popup: true, Volume: 75}}
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) || e == nil && len(b) == 0 {
		return s, nil
	}
	if e != nil {
		return s, e
	}
	return s, json.Unmarshal(b, &s)
}

func save(path string, s *State) error {
	b, e := json.MarshalIndent(s, "", " ")
	if e != nil {
		return e
	}
	tmp := path + ".tmp"
	if e = os.WriteFile(tmp, b, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, path)
}
