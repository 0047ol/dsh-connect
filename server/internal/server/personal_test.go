package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/deepseek/dsh-connect/server/internal/protocol"
	"github.com/deepseek/dsh-connect/server/internal/store"
)

func createPersonalMember(t *testing.T, environment *adminEnvironment, ownerToken, email string) (store.User, string) {
	t.Helper()
	status, body := testRequest(t, http.MethodPost, environment.http.URL+"/v1/admin/users", ownerToken, map[string]string{
		"email": email, "displayName": email, "password": "member-password", "role": store.RoleMember,
	})
	if status != http.StatusCreated {
		t.Fatalf("create member status=%d body=%s", status, body)
	}
	var member store.User
	decodeTestJSON(t, body, &member)
	token, _ := environment.login(t, email, "member-password")
	return member, token
}

func createPersonalPairingCode(t *testing.T, environment *adminEnvironment, token string) createPairingCodeResponse {
	t.Helper()
	status, body := testRequest(t, http.MethodPost, environment.http.URL+"/v1/me/pairing-codes", token, nil)
	if status != http.StatusCreated {
		t.Fatalf("create personal code status=%d body=%s", status, body)
	}
	var response createPairingCodeResponse
	decodeTestJSON(t, body, &response)
	if response.Code == "" || response.PairingID == 0 {
		t.Fatalf("invalid personal pairing code: %+v", response)
	}
	return response
}

func pairConnectorUsingCode(t *testing.T, environment *testEnvironment, code string, workspaces []protocol.Workspace, scopes []string) pairedConnector {
	t.Helper()
	connection := dialWebSocket(t, environment.http.URL, "/v1/connector/ws", "")
	t.Cleanup(func() { _ = connection.Close(websocket.StatusNormalClosure, "test complete") })
	writeTestFrame(t, connection, protocol.PairStart{
		V: 1, Type: protocol.TypePairStart, RequestID: "personal-pair-start",
		PairingCode: code, DeviceName: "Personal Desktop", ConnectorVersion: "1.2.3",
	})
	challenge := readTestFrame[protocol.PairChallenge](t, connection)
	if challenge.OwnerAccount == "" {
		t.Fatal("personal pairing challenge omitted its server-derived owner account")
	}
	writeTestFrame(t, connection, protocol.PairAuthorize{
		V: 1, Type: protocol.TypePairAuthorize, RequestID: "personal-pair-authorize",
		PairingToken: challenge.PairingToken, Workspaces: workspaces, Scopes: scopes,
	})
	complete := readTestFrame[protocol.PairComplete](t, connection)
	if complete.Type != protocol.TypePairComplete || complete.DeviceToken == "" {
		t.Fatalf("personal pairing failed: %+v", complete)
	}
	return pairedConnector{connection: connection, deviceID: complete.DeviceID, deviceToken: complete.DeviceToken, fingerprint: complete.Fingerprint}
}

func TestPersonalPairingOwnershipAndOwnerAccess(t *testing.T) {
	environment := newAdminEnvironment(t)
	ownerToken, _ := environment.login(t, testOwnerEmail, testOwnerPassword)
	memberA, tokenA := createPersonalMember(t, environment, ownerToken, "personal-a@example.com")
	_, tokenB := createPersonalMember(t, environment, ownerToken, "personal-b@example.com")

	status, body := testRequest(t, http.MethodPost, environment.http.URL+"/v1/me/pairing-codes", tokenA, map[string]string{"ownerUserId": "someone-else"})
	assertErrorResponse(t, status, body, http.StatusBadRequest, protocol.CodeInvalidRequest)
	codeA := createPersonalPairingCode(t, environment, tokenA)
	connectorA := pairConnectorUsingCode(t, environment.testEnvironment, codeA.Code,
		[]protocol.Workspace{{ID: "ws-a", Name: "A", Path: "/private/a"}}, []string{"read", "prompt"})
	record, err := environment.server.store.Device(context.Background(), connectorA.deviceID)
	if err != nil || record.Device.OwnerUserID != memberA.ID {
		t.Fatalf("paired owner=%q err=%v; want %q", record.Device.OwnerUserID, err, memberA.ID)
	}

	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/me/pairing-codes", tokenA, nil)
	if status != http.StatusOK {
		t.Fatalf("list A codes status=%d body=%s", status, body)
	}
	var codes pairingCodeListResponse
	decodeTestJSON(t, body, &codes)
	if len(codes.Codes) != 1 || codes.Codes[0].DeviceID != connectorA.deviceID {
		t.Fatalf("A codes=%+v", codes.Codes)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/me/pairing-codes", tokenB, nil)
	if status != http.StatusOK || string(body) != "{\"codes\":[]}\n" {
		t.Fatalf("B saw A codes status=%d body=%s", status, body)
	}
	// Legacy bootstrap codes remain unowned and never enter a personal list.
	createPairingCode(t, environment.testEnvironment)
	legacyConnector := pairConnector(t, environment.testEnvironment)
	legacyRecord, err := environment.server.store.Device(context.Background(), legacyConnector.deviceID)
	if err != nil || legacyRecord.Device.OwnerUserID != "" {
		t.Fatalf("legacy owner=%q err=%v; want empty", legacyRecord.Device.OwnerUserID, err)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/me/pairing-codes", tokenA, nil)
	decodeTestJSON(t, body, &codes)
	if status != http.StatusOK || len(codes.Codes) != 1 {
		t.Fatalf("personal list leaked legacy codes: status=%d body=%s", status, body)
	}

	phoneA := loginMobile(t, environment, memberA.Email, "member-password", "A phone")
	phoneB := loginMobile(t, environment, "personal-b@example.com", "member-password", "B phone")
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/mobile/access", phoneA.AccessToken, nil)
	var access protocol.MobileAccessOverviewResponse
	decodeTestJSON(t, body, &access)
	if status != http.StatusOK || len(access.Desktops) != 1 || access.Desktops[0].DeviceID != connectorA.deviceID ||
		len(access.Desktops[0].AvailableWorkspaces) != 1 || len(access.Desktops[0].AvailableScopes) != 2 {
		t.Fatalf("owner without policy access status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/mobile/access", phoneB.AccessToken, nil)
	decodeTestJSON(t, body, &access)
	if status != http.StatusOK || len(access.Desktops) != 0 {
		t.Fatalf("other user inherited ownership: status=%d body=%s", status, body)
	}

	status, body = testRequest(t, http.MethodPatch, environment.http.URL+"/v1/me/desktop-devices/"+connectorA.deviceID, tokenB, map[string]string{"deviceName": "stolen"})
	assertErrorResponse(t, status, body, http.StatusNotFound, protocol.CodeNotFound)
	status, body = testRequest(t, http.MethodPost, environment.http.URL+"/v1/me/desktop-devices/"+connectorA.deviceID+"/revoke", tokenB, nil)
	assertErrorResponse(t, status, body, http.StatusNotFound, protocol.CodeNotFound)
	status, body = testRequest(t, http.MethodPatch, environment.http.URL+"/v1/me/desktop-devices/"+connectorA.deviceID, tokenA, map[string]string{"deviceName": "A renamed"})
	if status != http.StatusOK || !strings.Contains(string(body), "A renamed") {
		t.Fatalf("owner rename status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/me/desktop-devices", tokenB, nil)
	if status != http.StatusOK || string(body) != "{\"devices\":[]}\n" {
		t.Fatalf("B desktop list status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/me/mobile-devices", tokenA, nil)
	var mobileDevices protocol.MobileDeviceListResponse
	decodeTestJSON(t, body, &mobileDevices)
	if status != http.StatusOK || len(mobileDevices.Devices) != 1 || mobileDevices.Devices[0].MobileDeviceID != phoneA.MobileDeviceID {
		t.Fatalf("A mobile devices status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodPost, environment.http.URL+"/v1/me/mobile-devices/"+phoneB.MobileDeviceID+"/revoke", tokenA, nil)
	assertErrorResponse(t, status, body, http.StatusNotFound, protocol.CodeNotFound)
	status, body = testRequest(t, http.MethodPost, environment.http.URL+"/v1/me/mobile-devices/"+phoneA.MobileDeviceID+"/revoke", tokenA, nil)
	if status != http.StatusOK {
		t.Fatalf("own mobile revoke status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/mobile/me", phoneA.AccessToken, nil)
	assertErrorResponse(t, status, body, http.StatusUnauthorized, protocol.CodeUnauthorized)

	status, body = testRequest(t, http.MethodPost, environment.http.URL+"/v1/me/desktop-devices/"+connectorA.deviceID+"/revoke", tokenA, nil)
	if status != http.StatusOK {
		t.Fatalf("owner revoke status=%d body=%s", status, body)
	}
	record, err = environment.server.store.Device(context.Background(), connectorA.deviceID)
	if err != nil || record.Device.Status != "revoked" || record.DeviceTokenHash != "" {
		t.Fatalf("revoked device=%+v err=%v", record, err)
	}
	if _, err := environment.server.store.AuthenticateDevice(context.Background(), store.HashToken(connectorA.deviceToken), nowUTC()); !errors.Is(err, store.ErrDeviceNotFound) {
		t.Fatalf("revoked token authenticated error=%v", err)
	}
	record, err = environment.server.store.Device(context.Background(), connectorA.deviceID)
	if err != nil || record.Device.Status != "revoked" {
		t.Fatalf("revoked device was resurrected: %+v err=%v", record, err)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/me/desktop-devices", testBootstrapToken, nil)
	assertErrorResponse(t, status, body, http.StatusForbidden, protocol.CodeForbidden)
}

func TestPersonalVisibilityFiltersDirectAPIAudienceAndDeviceDirectory(t *testing.T) {
	environment := newAdminEnvironment(t)
	ownerToken, _ := environment.login(t, testOwnerEmail, testOwnerPassword)
	memberA, tokenA := createPersonalMember(t, environment, ownerToken, "visibility-a@example.com")
	memberB, tokenB := createPersonalMember(t, environment, ownerToken, "visibility-b@example.com")
	code := createPersonalPairingCode(t, environment, tokenA)
	connector := pairConnectorUsingCode(t, environment.testEnvironment, code.Code, []protocol.Workspace{
		{ID: "ws-1", Name: "One", Path: "/private/one"}, {ID: "ws-2", Name: "Two", Path: "/private/two"},
	}, []string{"read", "prompt", "cancel", "approve"})
	allowUserAccess(t, environment, memberB.ID, connector.deviceID, []string{"ws-1", "ws-2"}, []string{"read", "prompt", "cancel", "approve"})
	phoneA := loginMobile(t, environment, memberA.Email, "member-password", "A visibility phone")
	phoneB := loginMobile(t, environment, memberB.Email, "member-password", "B visibility phone")
	visibilityPath := environment.http.URL + "/v1/me/desktop-devices/" + connector.deviceID + "/workspaces/ws-1/mobile-visibility"

	for _, invalid := range []map[string]any{{}, {"visible": nil}, {"visible": true, "extra": true}, {"visible": "false"}} {
		status, body := testRequest(t, http.MethodPut, visibilityPath, tokenA, invalid)
		assertErrorResponse(t, status, body, http.StatusBadRequest, protocol.CodeInvalidRequest)
	}
	status, body := testRequest(t, http.MethodPut, visibilityPath, tokenA, map[string]bool{"visible": false})
	if status != http.StatusOK {
		t.Fatalf("hide status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/mobile/workspaces", phoneA.AccessToken, nil)
	var workspaces protocol.MobileWorkspaceListResponse
	decodeTestJSON(t, body, &workspaces)
	if status != http.StatusOK || len(workspaces.Workspaces) != 1 || workspaces.Workspaces[0].Workspace.ID != "ws-2" {
		t.Fatalf("hidden workspace remained listed: status=%d body=%s", status, body)
	}
	for _, direct := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/v1/mobile/sessions/sess-1/messages?deviceId=" + connector.deviceID + "&workspaceId=ws-1", nil},
		{http.MethodGet, "/v1/mobile/workspaces/ws-1/model?deviceId=" + connector.deviceID, nil},
		{http.MethodGet, "/v1/mobile/sessions?deviceId=" + connector.deviceID + "&workspaceId=ws-1", nil},
		{http.MethodPost, "/v1/mobile/sessions/sess-1/prompt", map[string]any{"requestId": "hidden-prompt", "deviceId": connector.deviceID, "workspaceId": "ws-1", "mode": "queue", "text": "no"}},
		{http.MethodPost, "/v1/mobile/sessions/sess-1/cancel", map[string]any{"requestId": "hidden-cancel", "deviceId": connector.deviceID, "workspaceId": "ws-1"}},
	} {
		status, body = testRequest(t, direct.method, environment.http.URL+direct.path, phoneA.AccessToken, direct.body)
		assertErrorResponse(t, status, body, http.StatusForbidden, protocol.CodeForbidden)
	}

	// A shared user has an independent preference and can restore it even after hiding.
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/mobile/workspaces", phoneB.AccessToken, nil)
	decodeTestJSON(t, body, &workspaces)
	if status != http.StatusOK || len(workspaces.Workspaces) != 2 {
		t.Fatalf("A preference affected B: status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodPut, visibilityPath, tokenB, map[string]bool{"visible": false})
	if status != http.StatusOK {
		t.Fatalf("shared user hide status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/me/desktop-devices", tokenB, nil)
	var sharedDevices personalDesktopDeviceListResponse
	decodeTestJSON(t, body, &sharedDevices)
	if status != http.StatusOK || len(sharedDevices.Devices) != 1 || sharedDevices.Devices[0].Ownership != "shared" {
		t.Fatalf("shared personal directory status=%d body=%s", status, body)
	}
	shared := sharedDevices.Devices[0]
	if shared.Fingerprint != "" || shared.HasToken != nil || len(shared.Workspaces) != 2 {
		t.Fatalf("shared device leaked management metadata: %+v", shared)
	}
	for _, workspace := range shared.Workspaces {
		if workspace.Path != "" || (workspace.ID == "ws-1" && (workspace.MobileVisible == nil || *workspace.MobileVisible)) {
			t.Fatalf("shared workspace is not restorable from Web: %+v", workspace)
		}
	}
	status, body = testRequest(t, http.MethodPut, visibilityPath, tokenB, map[string]bool{"visible": true})
	if status != http.StatusOK {
		t.Fatalf("shared user restore status=%d body=%s", status, body)
	}
	// Hide for B again so neither account is an audience for ws-1.
	status, body = testRequest(t, http.MethodPut, visibilityPath, tokenB, map[string]bool{"visible": false})
	if status != http.StatusOK {
		t.Fatalf("shared user second hide status=%d body=%s", status, body)
	}
	audienceRaw := connectorRequest(t, connector.connection, protocol.ConnectorMethodInteractionAudience, map[string]string{"workspaceId": "ws-1"})
	var audience protocol.InteractionAudienceResponse
	decodeTestJSON(t, audienceRaw, &audience)
	if audience.Watching {
		t.Fatal("hidden users remained an interaction audience")
	}
	audienceRaw = connectorRequest(t, connector.connection, protocol.ConnectorMethodInteractionAudience, map[string]string{"workspaceId": "ws-2"})
	decodeTestJSON(t, audienceRaw, &audience)
	if !audience.Watching {
		t.Fatal("visible shared workspace lost its interaction audience")
	}

	environment.server.interactions.Put(connector.deviceID, protocol.InteractionRequestData{
		InteractionID: "int-hidden", Kind: protocol.InteractionKindApproval, SessionID: "sess-1", WorkspaceID: "ws-1",
		Title: "Hidden approval", CreatedAt: nowUTC(), ExpiresAt: nowUTC().Add(time.Minute),
	}, nowUTC())
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/mobile/interactions", phoneA.AccessToken, nil)
	var interactions protocol.MobileInteractionListResponse
	decodeTestJSON(t, body, &interactions)
	if status != http.StatusOK || len(interactions.Interactions) != 0 {
		t.Fatalf("hidden interaction delivered: status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodPost, environment.http.URL+"/v1/mobile/interactions/int-hidden/decision", phoneA.AccessToken, map[string]string{
		"requestId": "hidden-decision", "decision": "allow-once",
	})
	assertErrorResponse(t, status, body, http.StatusForbidden, protocol.CodeForbidden)

	// Hiding every workspace does not remove the owned device directory entry.
	status, body = testRequest(t, http.MethodPut, environment.http.URL+"/v1/me/desktop-devices/"+connector.deviceID+"/workspaces/ws-2/mobile-visibility", tokenA, map[string]bool{"visible": false})
	if status != http.StatusOK {
		t.Fatalf("hide second workspace status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/mobile/devices", phoneA.AccessToken, nil)
	var directory protocol.MobileOwnedDeviceListResponse
	decodeTestJSON(t, body, &directory)
	if status != http.StatusOK || len(directory.Devices) != 1 || directory.Devices[0].VisibleWorkspaceCount != 0 || directory.Devices[0].TotalWorkspaceCount != 2 {
		t.Fatalf("all-hidden directory status=%d body=%s", status, body)
	}
	if strings.Contains(string(body), "/private/") || strings.Contains(string(body), "fingerprint") || strings.Contains(string(body), "token") || strings.Contains(string(body), "Hash") {
		t.Fatalf("device directory leaked sensitive metadata: %s", body)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/mobile/devices", phoneB.AccessToken, nil)
	if status != http.StatusOK || string(body) != "{\"devices\":[]}\n" {
		t.Fatalf("shared device appeared as owned: status=%d body=%s", status, body)
	}

	// Restoring preserves the original owner access without creating a policy.
	status, body = testRequest(t, http.MethodPut, visibilityPath, tokenA, map[string]bool{"visible": true})
	if status != http.StatusOK {
		t.Fatalf("restore status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/mobile/workspaces", phoneA.AccessToken, nil)
	decodeTestJSON(t, body, &workspaces)
	if status != http.StatusOK || len(workspaces.Workspaces) != 1 || workspaces.Workspaces[0].Workspace.ID != "ws-1" {
		t.Fatalf("restore did not re-enable owner access: status=%d body=%s", status, body)
	}
	// A visible preference cannot create permission for an otherwise denied user.
	status, body = testRequest(t, http.MethodPut, visibilityPath, ownerToken, map[string]bool{"visible": true})
	assertErrorResponse(t, status, body, http.StatusForbidden, protocol.CodeForbidden)
}

func TestMobileRequestIDActorIsolationAndLegacyFailClosed(t *testing.T) {
	environment := newAdminEnvironment(t)
	ownerToken, _ := environment.login(t, testOwnerEmail, testOwnerPassword)
	memberA, tokenA := createPersonalMember(t, environment, ownerToken, "actor-a@example.com")
	memberB, _ := createPersonalMember(t, environment, ownerToken, "actor-b@example.com")
	code := createPersonalPairingCode(t, environment, tokenA)
	connector := pairConnectorUsingCode(t, environment.testEnvironment, code.Code,
		[]protocol.Workspace{{ID: "ws-1", Name: "One", Path: "/private/one"}}, []string{"read", "prompt"})
	allowUserAccess(t, environment, memberB.ID, connector.deviceID, []string{"ws-1"}, []string{"read", "prompt"})
	phoneA := loginMobile(t, environment, memberA.Email, "member-password", "Actor A")
	phoneB := loginMobile(t, environment, memberB.Email, "member-password", "Actor B")

	const requestID = "shared-request-id"
	type httpResult struct {
		userID string
		status int
		body   []byte
	}
	results := make(chan httpResult, 2)
	for _, phone := range []protocol.MobileSessionResponse{phoneA, phoneB} {
		phone := phone
		go func() {
			status, body := testRequest(t, http.MethodPost, environment.http.URL+"/v1/mobile/sessions", phone.AccessToken, map[string]string{
				"requestId": requestID, "deviceId": connector.deviceID, "workspaceId": "ws-1",
			})
			results <- httpResult{userID: phone.User.ID, status: status, body: body}
		}()
	}
	// Both actors must reach the Connector concurrently with distinct stable
	// wire ids, otherwise the Connector cache would share the first result.
	expectedWireIDs := map[string]bool{
		mobileWireRequestID(memberA.ID, requestID): true,
		mobileWireRequestID(memberB.ID, requestID): true,
	}
	for index := 1; index <= 2; index++ {
		command := readTestFrame[protocol.Command](t, connector.connection)
		if !expectedWireIDs[command.RequestID] || command.RequestID == requestID || command.Method != protocol.MethodSessionCreate {
			t.Fatalf("actor command=%+v", command)
		}
		delete(expectedWireIDs, command.RequestID)
		writeTestFrame(t, connector.connection, protocol.Result{
			V: 1, Type: protocol.TypeResult, RequestID: command.RequestID,
			Result: json.RawMessage(`{"sessionId":"sess-actor-` + string(rune('0'+index)) + `","workspaceId":"ws-1"}`),
		})
	}
	createdByUser := make(map[string]string, 2)
	for range 2 {
		result := <-results
		if result.status != http.StatusCreated {
			t.Fatalf("actor create status=%d body=%s", result.status, result.body)
		}
		var created protocol.SessionCreateResult
		decodeTestJSON(t, result.body, &created)
		createdByUser[result.userID] = created.SessionID
	}
	if createdByUser[memberA.ID] == createdByUser[memberB.ID] {
		t.Fatalf("actors shared one in-flight result: %+v", createdByUser)
	}
	for _, phone := range []protocol.MobileSessionResponse{phoneA, phoneB} {
		status, body := testRequest(t, http.MethodPost, environment.http.URL+"/v1/mobile/sessions", phone.AccessToken, map[string]string{
			"requestId": requestID, "deviceId": connector.deviceID, "workspaceId": "ws-1",
		})
		if status != http.StatusCreated {
			t.Fatalf("same-actor replay status=%d body=%s", status, body)
		}
		var replay protocol.SessionCreateResult
		decodeTestJSON(t, body, &replay)
		if replay.SessionID != createdByUser[phone.User.ID] {
			t.Fatalf("cross-actor replay got=%q want=%q", replay.SessionID, createdByUser[phone.User.ID])
		}
		record, found, err := environment.server.store.IdempotencyForActor(context.Background(), phone.User.ID, requestID)
		if err != nil || !found || record.ActorUserID != phone.User.ID {
			t.Fatalf("actor persistence record=%+v found=%t err=%v", record, found, err)
		}
	}

	// A pre-actor record is ambiguous: reject instead of replaying or resubmitting.
	legacyRequestID := "legacy-mobile-request"
	params := map[string]string{"workspaceId": "ws-1"}
	raw, _ := json.Marshal(params)
	now := nowUTC()
	if err := environment.server.store.CompleteIdempotency(context.Background(), store.IdempotencyRecord{
		RequestID: legacyRequestID, Method: protocol.MethodSessionCreate, DeviceID: connector.deviceID,
		RequestHash: hashRequest(protocol.MethodSessionCreate, connector.deviceID, raw),
		Result:      json.RawMessage(`{"sessionId":"legacy-session","workspaceId":"ws-1"}`), CreatedAt: now, CompletedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	status, body := testRequest(t, http.MethodPost, environment.http.URL+"/v1/mobile/sessions", phoneA.AccessToken, map[string]string{
		"requestId": legacyRequestID, "deviceId": connector.deviceID, "workspaceId": "ws-1",
	})
	assertErrorResponse(t, status, body, http.StatusConflict, protocol.CodeIdempotencyConflict)
}

func TestMobileWireRequestIDStableNamespacingAndResponseRestore(t *testing.T) {
	const requestID = "client-request-id"
	wireA := mobileWireRequestID("user-a", requestID)
	wireB := mobileWireRequestID("user-b", requestID)
	if wireA == wireB || wireA == requestID || wireA != mobileWireRequestID("user-a", requestID) {
		t.Fatalf("unstable actor wire ids: %q %q", wireA, wireB)
	}
	result := restoreMobileRequestID(json.RawMessage(`{"sessionId":"sess-1","requestId":"`+wireA+`","status":"accepted"}`), "user-a", requestID)
	var accepted protocol.SessionPromptResult
	decodeTestJSON(t, result, &accepted)
	if accepted.RequestID != requestID || accepted.SessionID != "sess-1" || accepted.Status != "accepted" {
		t.Fatalf("restored result=%s", result)
	}
}

func TestVisibilityRechecksTranscriptBeforeResponse(t *testing.T) {
	environment := newAdminEnvironment(t)
	ownerToken, _ := environment.login(t, testOwnerEmail, testOwnerPassword)
	member, token := createPersonalMember(t, environment, ownerToken, "inflight-visibility@example.com")
	code := createPersonalPairingCode(t, environment, token)
	connector := pairConnectorUsingCode(t, environment.testEnvironment, code.Code,
		[]protocol.Workspace{{ID: "ws-1", Name: "One", Path: "/private/one"}}, []string{"read"})
	phone := loginMobile(t, environment, member.Email, "member-password", "Inflight phone")
	type outcome struct {
		status int
		body   []byte
	}
	result := make(chan outcome, 1)
	go func() {
		status, body := testRequest(t, http.MethodGet,
			environment.http.URL+"/v1/mobile/sessions/sess-1/messages?deviceId="+connector.deviceID+"&workspaceId=ws-1", phone.AccessToken, nil)
		result <- outcome{status: status, body: body}
	}()
	command := readTestFrame[protocol.Command](t, connector.connection)
	if command.Method != protocol.MethodSessionTranscript {
		t.Fatalf("method=%q", command.Method)
	}
	status, body := testRequest(t, http.MethodPut,
		environment.http.URL+"/v1/me/desktop-devices/"+connector.deviceID+"/workspaces/ws-1/mobile-visibility", token, map[string]bool{"visible": false})
	if status != http.StatusOK {
		t.Fatalf("hide status=%d body=%s", status, body)
	}
	writeTestFrame(t, connector.connection, protocol.Result{
		V: 1, Type: protocol.TypeResult, RequestID: command.RequestID,
		Result: json.RawMessage(`{"messages":[]}`),
	})
	response := <-result
	assertErrorResponse(t, response.status, response.body, http.StatusForbidden, protocol.CodeForbidden)
}

func TestQueueRestoresOnlyCurrentActorOriginalRequestID(t *testing.T) {
	environment := newAdminEnvironment(t)
	ownerToken, _ := environment.login(t, testOwnerEmail, testOwnerPassword)
	member, token := createPersonalMember(t, environment, ownerToken, "queue-restore@example.com")
	code := createPersonalPairingCode(t, environment, token)
	connector := pairConnectorUsingCode(t, environment.testEnvironment, code.Code,
		[]protocol.Workspace{{ID: "ws-1", Name: "One", Path: "/private/one"}}, []string{"read", "prompt"})
	phone := loginMobile(t, environment, member.Email, "member-password", "Queue phone")
	const original = "queue-original-request"
	now := nowUTC()
	if err := environment.server.store.CompleteIdempotency(context.Background(), store.IdempotencyRecord{
		RequestID: original, ActorUserID: member.ID, Method: protocol.MethodSessionPrompt, DeviceID: connector.deviceID,
		RequestHash: "hash", CreatedAt: now, CompletedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	otherWire := mobileWireRequestID("another-user", original)
	go func() {
		command := readTestFrame[protocol.Command](t, connector.connection)
		page, _ := json.Marshal(protocol.MobileQueuePage{Items: []protocol.MobileQueueItem{
			{ID: "mine", RequestID: mobileWireRequestID(member.ID, original), Text: "mine"},
			{ID: "other", RequestID: otherWire, Text: "other"},
		}})
		writeTestFrame(t, connector.connection, protocol.Result{V: 1, Type: protocol.TypeResult, RequestID: command.RequestID, Result: page})
	}()
	status, body := testRequest(t, http.MethodGet,
		environment.http.URL+"/v1/mobile/sessions/sess-1/queue?deviceId="+connector.deviceID+"&workspaceId=ws-1", phone.AccessToken, nil)
	var page protocol.MobileQueuePage
	decodeTestJSON(t, body, &page)
	if status != http.StatusOK || len(page.Items) != 2 || page.Items[0].RequestID != original || page.Items[1].RequestID != otherWire {
		t.Fatalf("queue request ids status=%d body=%s", status, body)
	}
}

func TestAuthorizePairingRejectsDisabledOwner(t *testing.T) {
	environment := newAdminEnvironment(t)
	ownerToken, _ := environment.login(t, testOwnerEmail, testOwnerPassword)
	member, token := createPersonalMember(t, environment, ownerToken, "authorize-disabled@example.com")
	code := createPersonalPairingCode(t, environment, token)
	connection := dialWebSocket(t, environment.http.URL, "/v1/connector/ws", "")
	defer connection.Close(websocket.StatusNormalClosure, "test complete")
	writeTestFrame(t, connection, protocol.PairStart{
		V: 1, Type: protocol.TypePairStart, RequestID: "disabled-owner-start",
		PairingCode: code.Code, DeviceName: "Disabled Owner Desktop", ConnectorVersion: "1.0.0",
	})
	challenge := readTestFrame[protocol.PairChallenge](t, connection)
	status, body := testRequest(t, http.MethodPatch, environment.http.URL+"/v1/admin/users/"+member.ID, ownerToken, map[string]string{"status": store.UserStatusDisabled})
	if status != http.StatusOK {
		t.Fatalf("disable status=%d body=%s", status, body)
	}
	_, err := environment.server.store.AuthorizePairing(context.Background(), challenge.DeviceID,
		store.HashToken(challenge.PairingToken), store.HashToken("new-device-token"),
		[]protocol.Workspace{{ID: "ws-1", Name: "One", Path: "/private/one"}}, []string{"read"}, nowUTC())
	if !errors.Is(err, store.ErrPairingChallengeInvalid) {
		t.Fatalf("disabled owner authorization error=%v", err)
	}
	record, loadErr := environment.server.store.Device(context.Background(), challenge.DeviceID)
	if loadErr != nil || record.Device.Status != "revoked" || record.DeviceTokenHash != "" {
		t.Fatalf("disabled owner device=%+v err=%v", record, loadErr)
	}
}

func TestDisableAndDeleteUserRevokeOwnedDesktop(t *testing.T) {
	environment := newAdminEnvironment(t)
	ownerToken, _ := environment.login(t, testOwnerEmail, testOwnerPassword)
	member, token := createPersonalMember(t, environment, ownerToken, "disable-owner@example.com")
	code := createPersonalPairingCode(t, environment, token)
	phone := loginMobile(t, environment, member.Email, "member-password", "Disable phone")
	connector := pairConnectorUsingCode(t, environment.testEnvironment, code.Code,
		[]protocol.Workspace{{ID: "ws-1", Name: "One", Path: "/private/one"}}, []string{"read"})
	if err := environment.server.store.SetMobileWorkspaceVisibility(context.Background(), member.ID, connector.deviceID, "ws-1", false, nowUTC()); err != nil {
		t.Fatal(err)
	}
	status, body := testRequest(t, http.MethodPatch, environment.http.URL+"/v1/admin/users/"+member.ID, ownerToken, map[string]string{"status": store.UserStatusDisabled})
	if status != http.StatusOK {
		t.Fatalf("disable status=%d body=%s", status, body)
	}
	record, err := environment.server.store.Device(context.Background(), connector.deviceID)
	if err != nil || record.Device.Status != "revoked" || record.DeviceTokenHash != "" {
		t.Fatalf("owned device after disable=%+v err=%v", record, err)
	}
	deadline := time.Now().Add(time.Second)
	for environment.server.hub.Get(connector.deviceID) != nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if environment.server.hub.Get(connector.deviceID) != nil {
		t.Fatal("owned Connector remained connected after account disable")
	}
	status, body = testRequest(t, http.MethodPatch, environment.http.URL+"/v1/admin/users/"+member.ID, ownerToken, map[string]string{"status": store.UserStatusActive})
	if status != http.StatusOK {
		t.Fatalf("re-enable status=%d body=%s", status, body)
	}
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/admin/auth/me", token, nil)
	assertErrorResponse(t, status, body, http.StatusUnauthorized, protocol.CodeUnauthorized)
	status, body = testRequest(t, http.MethodGet, environment.http.URL+"/v1/mobile/me", phone.AccessToken, nil)
	assertErrorResponse(t, status, body, http.StatusUnauthorized, protocol.CodeUnauthorized)
	status, body = testRequest(t, http.MethodPost, environment.http.URL+"/v1/mobile/auth/refresh", "", map[string]string{"refreshToken": phone.RefreshToken})
	assertErrorResponse(t, status, body, http.StatusUnauthorized, protocol.CodeUnauthorized)

	status, body = testRequest(t, http.MethodDelete, environment.http.URL+"/v1/admin/users/"+member.ID, ownerToken, nil)
	if status != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", status, body)
	}
	preferences, err := environment.server.store.MobileWorkspaceVisibility(context.Background(), member.ID, connector.deviceID)
	if err != nil || len(preferences) != 0 {
		t.Fatalf("visibility rows survived user deletion: %+v err=%v", preferences, err)
	}
}
