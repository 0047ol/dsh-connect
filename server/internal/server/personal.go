package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/deepseek/dsh-connect/server/internal/protocol"
	"github.com/deepseek/dsh-connect/server/internal/store"
)

func personalActor(r *http.Request) (adminActor, *protocol.Error) {
	actor, ok := adminFromContext(r.Context())
	if !ok {
		return adminActor{}, errorPtr(protocol.NewError(protocol.CodeUnauthorized, "web authentication required", false))
	}
	if actor.ViaBearer {
		return adminActor{}, errorPtr(protocol.NewError(protocol.CodeForbidden, "bootstrap token cannot manage personal resources", false))
	}
	return actor, nil
}

func (s *Server) handleMeCreatePairingCode(w http.ResponseWriter, r *http.Request) {
	actor, commandError := personalActor(r)
	if commandError != nil {
		writeAPIError(w, *commandError)
		return
	}
	if r.ContentLength != 0 {
		var body struct{}
		if commandError := decodeJSON(w, r, s.config.MaxPayloadBytes, &body); commandError != nil {
			writeAPIError(w, *commandError)
			return
		}
	}
	_, response, commandError := s.issuePairingCodeForUser(r, actor.User.ID, actor.User.ID)
	if commandError != nil {
		s.recordAdminAudit(r, "me.pairing_code.create", "error", commandError.Code)
		writeAPIError(w, *commandError)
		return
	}
	s.recordAdminAudit(r, "me.pairing_code.create", "success", "")
	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) handleMeListPairingCodes(w http.ResponseWriter, r *http.Request) {
	actor, commandError := personalActor(r)
	if commandError != nil {
		writeAPIError(w, *commandError)
		return
	}
	records, err := s.store.PairingCodesForCreator(r.Context(), actor.User.ID, 20)
	if err != nil {
		writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not load personal pairing codes", true))
		return
	}
	codes, commandError := s.pairingCodeViews(r.Context(), records)
	if commandError != nil {
		writeAPIError(w, *commandError)
		return
	}
	writeJSON(w, http.StatusOK, pairingCodeListResponse{Codes: codes})
}

type personalWorkspace struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Path          string `json:"path,omitempty"`
	MobileVisible *bool  `json:"mobileVisible,omitempty"`
}

type personalDesktopDevice struct {
	DeviceID         string              `json:"deviceId"`
	DeviceName       string              `json:"deviceName"`
	Fingerprint      string              `json:"fingerprint,omitempty"`
	ConnectorVersion string              `json:"connectorVersion"`
	OwnerUserID      string              `json:"ownerUserId,omitempty"`
	Status           string              `json:"status"`
	Workspaces       []personalWorkspace `json:"workspaces"`
	Scopes           []string            `json:"scopes"`
	CreatedAt        time.Time           `json:"createdAt"`
	UpdatedAt        time.Time           `json:"updatedAt"`
	LastSeenAt       *time.Time          `json:"lastSeenAt,omitempty"`
	HasToken         *bool               `json:"hasToken,omitempty"`
	Ownership        string              `json:"ownership"`
}

type personalDesktopDeviceListResponse struct {
	Devices []personalDesktopDevice `json:"devices"`
}

func personalDeviceBase(device protocol.Device, ownership string) personalDesktopDevice {
	return personalDesktopDevice{
		DeviceID: device.DeviceID, DeviceName: device.DeviceName, ConnectorVersion: device.ConnectorVersion,
		OwnerUserID: device.OwnerUserID, Status: device.Status, Workspaces: make([]personalWorkspace, 0),
		Scopes: append([]string(nil), device.Scopes...), CreatedAt: device.CreatedAt, UpdatedAt: device.UpdatedAt,
		LastSeenAt: device.LastSeenAt, Ownership: ownership,
	}
}

func (s *Server) handleMeDesktopDevices(w http.ResponseWriter, r *http.Request) {
	actor, commandError := personalActor(r)
	if commandError != nil {
		writeAPIError(w, *commandError)
		return
	}
	records, err := s.store.DevicesForOwner(r.Context(), actor.User.ID)
	if err != nil {
		writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not load personal desktop devices", true))
		return
	}
	devices := make([]personalDesktopDevice, 0, len(records))
	ownedIDs := make(map[string]struct{}, len(records))
	for _, record := range records {
		ownedIDs[record.Device.DeviceID] = struct{}{}
		device := record.Device
		visibility, err := s.store.MobileWorkspaceVisibility(r.Context(), actor.User.ID, device.DeviceID)
		if err != nil {
			writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not load mobile workspace visibility", true))
			return
		}
		result := personalDeviceBase(device, "owned")
		result.Fingerprint = device.Fingerprint
		hasToken := record.DeviceTokenHash != ""
		result.HasToken = &hasToken
		for index := range device.Workspaces {
			visible := true
			if configured, exists := visibility[device.Workspaces[index].ID]; exists {
				visible = configured
			}
			result.Workspaces = append(result.Workspaces, personalWorkspace{
				ID: device.Workspaces[index].ID, Name: device.Workspaces[index].Name,
				Path: device.Workspaces[index].Path, MobileVisible: &visible,
			})
		}
		devices = append(devices, result)
	}
	accessible, err := s.mobileUserDesktopsWithVisibility(r.Context(), actor.User.ID, false)
	if err != nil {
		writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not load shared desktop access", true))
		return
	}
	for _, desktop := range accessible {
		if _, owned := ownedIDs[desktop.device.DeviceID]; owned {
			continue
		}
		visibility, err := s.store.MobileWorkspaceVisibility(r.Context(), actor.User.ID, desktop.device.DeviceID)
		if err != nil {
			writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not load shared workspace visibility", true))
			return
		}
		result := personalDeviceBase(desktop.device, "shared")
		result.Scopes = []string{}
		scopeSet := make(map[string]struct{})
		for _, workspace := range desktop.workspaces {
			visible := true
			if configured, exists := visibility[workspace.summary.ID]; exists {
				visible = configured
			}
			result.Workspaces = append(result.Workspaces, personalWorkspace{
				ID: workspace.summary.ID, Name: workspace.summary.Name, MobileVisible: &visible,
			})
			for _, scope := range workspace.scopes {
				scopeSet[scope] = struct{}{}
			}
		}
		result.Scopes = orderScopes(setKeys(scopeSet))
		devices = append(devices, result)
	}
	writeJSON(w, http.StatusOK, personalDesktopDeviceListResponse{Devices: devices})
}

func (s *Server) handleMeUpdateDesktopDevice(w http.ResponseWriter, r *http.Request) {
	actor, commandError := personalActor(r)
	if commandError != nil {
		writeAPIError(w, *commandError)
		return
	}
	deviceID := r.PathValue("deviceId")
	if !validID(deviceID) {
		writeAPIError(w, protocol.NewError(protocol.CodeInvalidRequest, "valid deviceId required", false))
		return
	}
	var request updateDeviceRequest
	if commandError := decodeJSON(w, r, s.config.MaxPayloadBytes, &request); commandError != nil {
		writeAPIError(w, *commandError)
		return
	}
	if request.DeviceName == nil || !validText(*request.DeviceName, 256) {
		writeAPIError(w, protocol.NewError(protocol.CodeInvalidRequest, "deviceName is required", false))
		return
	}
	if err := s.store.RenameOwnedDevice(r.Context(), actor.User.ID, deviceID, *request.DeviceName, nowUTC()); err != nil {
		writePersonalDeviceStoreError(w, err, "update")
		return
	}
	s.recordAdminAudit(r, "me.desktop_device.update", "success", "")
	record, err := s.store.Device(r.Context(), deviceID)
	if err != nil || record.Device.OwnerUserID != actor.User.ID {
		writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not reload personal desktop device", true))
		return
	}
	writeJSON(w, http.StatusOK, adminDevice{Device: record.Device, HasToken: record.DeviceTokenHash != ""})
}

func (s *Server) handleMeRevokeDesktopDevice(w http.ResponseWriter, r *http.Request) {
	actor, commandError := personalActor(r)
	if commandError != nil {
		writeAPIError(w, *commandError)
		return
	}
	deviceID := r.PathValue("deviceId")
	if !validID(deviceID) {
		writeAPIError(w, protocol.NewError(protocol.CodeInvalidRequest, "valid deviceId required", false))
		return
	}
	if err := s.store.RevokeOwnedDevice(r.Context(), actor.User.ID, deviceID, nowUTC()); err != nil {
		writePersonalDeviceStoreError(w, err, "revoke")
		return
	}
	s.disconnectDesktops([]string{deviceID}, "device revoked by owner")
	s.recordAdminAudit(r, "me.desktop_device.revoke", "success", "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

type mobileVisibilityRequest struct {
	Visible *bool `json:"visible"`
}

type mobileVisibilityResponse struct {
	DeviceID    string    `json:"deviceId"`
	WorkspaceID string    `json:"workspaceId"`
	Visible     bool      `json:"visible"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func (s *Server) handleMeSetMobileVisibility(w http.ResponseWriter, r *http.Request) {
	actor, commandError := personalActor(r)
	if commandError != nil {
		writeAPIError(w, *commandError)
		return
	}
	deviceID := r.PathValue("deviceId")
	workspaceID := r.PathValue("workspaceId")
	if !validID(deviceID) || !validID(workspaceID) {
		writeAPIError(w, protocol.NewError(protocol.CodeInvalidRequest, "valid deviceId and workspaceId required", false))
		return
	}
	var request mobileVisibilityRequest
	if commandError := decodeJSON(w, r, s.config.MaxPayloadBytes, &request); commandError != nil {
		writeAPIError(w, *commandError)
		return
	}
	if request.Visible == nil {
		writeAPIError(w, protocol.NewError(protocol.CodeInvalidRequest, "visible boolean is required", false))
		return
	}
	// Evaluate access without the old preference so a hidden shared workspace
	// can be restored. A visible preference alone never creates permission.
	accessible, err := s.mobileUserDesktopsWithVisibility(r.Context(), actor.User.ID, false)
	if err != nil {
		writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not resolve personal desktop access", true))
		return
	}
	allowed := false
	for _, desktop := range accessible {
		if desktop.device.DeviceID != deviceID {
			continue
		}
		for _, workspace := range desktop.workspaces {
			if workspace.summary.ID == workspaceID && len(workspace.scopes) > 0 {
				allowed = true
				break
			}
		}
	}
	if !allowed {
		writeAPIError(w, protocol.NewError(protocol.CodeForbidden, "no current access to this desktop workspace", false))
		return
	}
	preferences, err := s.store.MobileWorkspaceVisibility(r.Context(), actor.User.ID, deviceID)
	if err != nil {
		writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not load mobile workspace visibility", true))
		return
	}
	before := true
	if configured, exists := preferences[workspaceID]; exists {
		before = configured
	}
	now := nowUTC()
	s.mobilePermissionMu.Lock()
	if err := s.store.SetMobileWorkspaceVisibility(r.Context(), actor.User.ID, deviceID, workspaceID, *request.Visible, now); err != nil {
		s.mobilePermissionMu.Unlock()
		writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not save mobile workspace visibility", true))
		return
	}
	s.cancelSpeechOperations(func(op speechOperation) bool { return op.UserID == actor.User.ID && op.DeviceID == deviceID })
	s.events.CloseUser(actor.User.ID)
	s.mobilePermissionMu.Unlock()
	details, _ := json.Marshal(map[string]any{
		"deviceId": deviceID, "workspaceId": workspaceID,
		"before": map[string]bool{"visible": before}, "after": map[string]bool{"visible": *request.Visible},
	})
	s.audit(store.AuditEntry{
		OccurredAt: now, Actor: auditActor(r), Action: "me.mobile_visibility.update",
		DeviceID: deviceID, Result: "success", SourceIP: sourceIP(r), Details: details,
	})
	writeJSON(w, http.StatusOK, mobileVisibilityResponse{DeviceID: deviceID, WorkspaceID: workspaceID, Visible: *request.Visible, UpdatedAt: now})
}

func (s *Server) handleMeMobileDevices(w http.ResponseWriter, r *http.Request) {
	actor, commandError := personalActor(r)
	if commandError != nil {
		writeAPIError(w, *commandError)
		return
	}
	records, err := s.store.MobileDevicesForUser(r.Context(), actor.User.ID)
	if err != nil {
		writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not load personal mobile devices", true))
		return
	}
	devices := make([]protocol.MobileDevice, 0, len(records))
	for _, record := range records {
		devices = append(devices, record.Device)
	}
	writeJSON(w, http.StatusOK, protocol.MobileDeviceListResponse{Devices: devices})
}

func (s *Server) handleMeRevokeMobileDevice(w http.ResponseWriter, r *http.Request) {
	actor, commandError := personalActor(r)
	if commandError != nil {
		writeAPIError(w, *commandError)
		return
	}
	mobileDeviceID := r.PathValue("mobileDeviceId")
	if !validID(mobileDeviceID) {
		writeAPIError(w, protocol.NewError(protocol.CodeInvalidRequest, "valid mobileDeviceId required", false))
		return
	}
	if err := s.store.RevokeMobileDeviceForUser(r.Context(), actor.User.ID, mobileDeviceID, nowUTC()); err != nil {
		if errors.Is(err, store.ErrMobileDeviceNotFound) {
			writeAPIError(w, protocol.NewError(protocol.CodeNotFound, "mobile device not found", false))
			return
		}
		writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not revoke personal mobile device", true))
		return
	}
	s.cancelSpeechOperations(func(op speechOperation) bool { return op.MobileDeviceID == mobileDeviceID })
	s.events.CloseMobile(mobileDeviceID)
	s.recordAdminAudit(r, "me.mobile_device.revoke", "success", "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (s *Server) handleMobileDevices(w http.ResponseWriter, r *http.Request) {
	actor, ok := mobileFromContext(r.Context())
	if !ok {
		writeAPIError(w, protocol.NewError(protocol.CodeUnauthorized, "mobile authentication required", false))
		return
	}
	records, err := s.store.DevicesForOwner(r.Context(), actor.User.ID)
	if err != nil {
		writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not load owned desktop devices", true))
		return
	}
	accessible, err := s.mobileUserDesktops(r.Context(), actor.User.ID)
	if err != nil {
		writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not resolve mobile workspace visibility", true))
		return
	}
	visibleCounts := make(map[string]int, len(accessible))
	for _, desktop := range accessible {
		visibleCounts[desktop.device.DeviceID] = len(desktop.workspaces)
	}
	devices := make([]protocol.MobileOwnedDevice, 0, len(records))
	for _, record := range records {
		device := record.Device
		devices = append(devices, protocol.MobileOwnedDevice{
			DeviceID: device.DeviceID, DeviceName: device.DeviceName,
			ConnectorVersion: device.ConnectorVersion, Status: device.Status,
			Online: s.hub.Get(device.DeviceID) != nil, LastSeenAt: device.LastSeenAt,
			VisibleWorkspaceCount: visibleCounts[device.DeviceID],
			TotalWorkspaceCount:   len(mobileWorkspaceSummaries(device.Workspaces)),
		})
	}
	writeJSON(w, http.StatusOK, protocol.MobileOwnedDeviceListResponse{Devices: devices})
}

func writePersonalDeviceStoreError(w http.ResponseWriter, err error, operation string) {
	if errors.Is(err, store.ErrDeviceNotFound) {
		writeAPIError(w, protocol.NewError(protocol.CodeNotFound, "desktop device not found", false))
		return
	}
	writeAPIError(w, protocol.NewError(protocol.CodeInternalError, "could not "+operation+" personal desktop device", true))
}

func (s *Server) disconnectDesktops(deviceIDs []string, reason string) {
	for _, deviceID := range deviceIDs {
		if connection := s.hub.Get(deviceID); connection != nil {
			connection.shutdown(reason)
		}
		s.cancelSpeechOperations(func(op speechOperation) bool { return op.DeviceID == deviceID })
		s.events.CloseDevice(deviceID)
	}
}
