package adminapi

import (
	"net/http"

	"github.com/F31/liteAIG/internal/platform/webkit"
)

const (
	CapabilityFederation        = "federation"
	CapabilityAdvancedRetention = "advanced_retention"
	CapabilityAdvancedEvidence  = "advanced_evidence"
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

func (s *Server) requireCapability(capability string) webkit.Middleware {
	return func(next webkit.Handler) webkit.Handler {
		return func(c *webkit.Context) error {
			if s.profileView != nil && !s.capabilities[capability] {
				return webkit.NewAPIError(http.StatusForbidden, "CAPABILITY_REQUIRED", map[string]any{
					"capability": capability,
					"profile":    s.profileView.Profile,
				})
			}
			return next(c)
		}
	}
}
