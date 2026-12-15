package adminapi

import (
	"net/http"

	"github.com/F31/liteAIG/internal/platform/webkit"
)

// ProfileView describes the active product profile for the Console.
type ProfileView struct {
	Profile      string   `json:"profile"`
	Capabilities []string `json:"capabilities"`
}

func (s *Server) profile(c *webkit.Context) error {
	if s.profileView == nil {
		return notImplemented()
	}
	return c.JSON(http.StatusOK, s.profileView)
}
