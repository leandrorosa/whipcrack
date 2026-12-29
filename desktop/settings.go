package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type settings struct {
	Skin     string
	Zoom     float32
	Placed   bool
	X, Y     int32
	HideList bool
	ListX    int32
	ListY    int32
	// The size of the playlist window in skin pixels.
	ListWidth, ListHeight int
	HideEqualizer         bool
	EqualizerX            int32
	EqualizerY            int32
	Tone                  tone
	Visual                int
	Remaining             bool
}

func loadJSON(file string, target any) error {
	content, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal(content, target)
}

func saveJSON(file string, value any) error {
	content, err := json.Marshal(value)
	if err != nil {
		return err
	}
	// Write beside the file first, so a crash never leaves half of it.
	temporary, err := os.CreateTemp(filepath.Dir(file), filepath.Base(file))
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if _, err := temporary.Write(content); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), file)
}
