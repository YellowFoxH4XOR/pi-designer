package api

import (
	"fmt"
	"net/http"

	"github.com/akki/pidesigner/internal/terminal"
)

// activity is an open agent terminal, as the menu bar, notch and Activity list
// show it. A CLI gives no reliable end-of-turn signal, so it is always
// "running": it says the agent is open, never that it finished.
type activity struct {
	ID             string `json:"runId"`
	ProjectID      string `json:"projectId"`
	ProjectName    string `json:"projectName"`
	ConversationID string `json:"conversationId"`
	Status         string `json:"status"`
	Phase          string `json:"phase"`
	Label          string `json:"label"`
	Agent          string `json:"model"`
	StartedAt      int64  `json:"startedAt"`
	Attention      bool   `json:"attention"`
}

// handleActivity reports open terminals and a stamp that changes with the
// project list. The Mac app also reads it to guard Quit.
func (s *Server) handleActivity(w http.ResponseWriter, r *http.Request) {
	projects, err := s.Store.ProjectsStamp()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Could not load activity")
		return
	}
	open := []terminal.Status{}
	if t := s.Runner.terminals(); t != nil {
		open = t.Running()
	}
	activities := []activity{}
	for _, t := range open {
		p, err := s.Store.GetProject(t.ProjectID)
		if err != nil {
			continue
		}
		activities = append(activities, activity{
			ID:        fmt.Sprintf("terminal:%s:%d", p.ID, t.StartedAt.UnixMilli()),
			ProjectID: p.ID, ProjectName: p.Name, ConversationID: t.ConversationID,
			Status: "running", Phase: "terminal", Label: t.AgentName + " is open",
			Agent: t.AgentName, StartedAt: t.StartedAt.UnixMilli(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"activities": activities, "projects": projects})
}
