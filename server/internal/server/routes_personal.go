package server

import "github.com/go-chi/chi/v5"

// personalRoutes uses Web adminAuth for every active role. These handlers only
// expose resources owned by the authenticated account; Mobile tokens are never
// accepted and no global Admin capability is inherited.
func (s *Server) personalRoutes(mux chi.Router) {
	mux.Route("/v1/me", func(r chi.Router) {
		r.Use(s.adminAuth)
		routeGET(r, "/pairing-codes", s.handleMeListPairingCodes)
		routePOST(r, "/pairing-codes", s.handleMeCreatePairingCode)
		routeGET(r, "/desktop-devices", s.handleMeDesktopDevices)
		routePATCH(r, "/desktop-devices/{deviceId}", s.handleMeUpdateDesktopDevice)
		routePOST(r, "/desktop-devices/{deviceId}/revoke", s.handleMeRevokeDesktopDevice)
		routePUT(r, "/desktop-devices/{deviceId}/workspaces/{workspaceId}/mobile-visibility", s.handleMeSetMobileVisibility)
		routeGET(r, "/mobile-devices", s.handleMeMobileDevices)
		routePOST(r, "/mobile-devices/{mobileDeviceId}/revoke", s.handleMeRevokeMobileDevice)
	})
}
