package api

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func (s *Server) loadPreferences() preferences {
	var p preferences
	path := filepath.Join(filepath.Dir(s.ProjectRoot), "preferences.json")
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	return p
}
