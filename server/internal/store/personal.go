package store

import (
	"context"
	"fmt"
	"time"

	"github.com/deepseek/dsh-connect/server/ent"
	"github.com/deepseek/dsh-connect/server/ent/device"
	"github.com/deepseek/dsh-connect/server/ent/mobiledevice"
	"github.com/deepseek/dsh-connect/server/ent/mobileworkspacepreference"
	"github.com/deepseek/dsh-connect/server/ent/pairingcode"
)

// PairingCodesForCreator lists only codes created by one Web user. Legacy
// admin/bootstrap codes have no creator and never appear in a personal list.
func (s *Store) PairingCodesForCreator(ctx context.Context, userID string, limit int) ([]PairingCodeRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	records, err := s.client.PairingCode.Query().
		Where(pairingcode.CreatedByUserIDEQ(userID)).
		Order(ent.Desc(pairingcode.FieldCreatedAt)).
		Limit(limit).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("list personal pairing codes: %w", err)
	}
	result := make([]PairingCodeRecord, 0, len(records))
	for _, record := range records {
		result = append(result, PairingCodeRecord{
			ID: record.ID, CreatedByUserID: record.CreatedByUserID, OwnerUserID: record.OwnerUserID,
			CreatedAt: record.CreatedAt, ExpiresAt: record.ExpiresAt, UsedAt: record.UsedAt, DeviceID: record.DeviceID,
		})
	}
	return result, nil
}

// DevicesForOwner lists only desktops assigned to one account.
func (s *Store) DevicesForOwner(ctx context.Context, userID string) ([]DeviceRecord, error) {
	records, err := s.client.Device.Query().
		Where(device.OwnerUserIDEQ(userID)).
		Order(ent.Asc(device.FieldID)).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("list owned devices: %w", err)
	}
	result := make([]DeviceRecord, 0, len(records))
	for _, record := range records {
		result = append(result, toDeviceRecord(record))
	}
	return result, nil
}

// OwnedDeviceIDs returns stable ids for post-commit connection cleanup.
func (s *Store) OwnedDeviceIDs(ctx context.Context, userID string) ([]string, error) {
	records, err := s.client.Device.Query().
		Where(device.OwnerUserIDEQ(userID)).
		Select(device.FieldID).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("list owned device ids: %w", err)
	}
	ids := make([]string, 0, len(records))
	for _, record := range records {
		ids = append(ids, record.ID)
	}
	return ids, nil
}

// RenameOwnedDevice makes ownership part of the conditional write, so a lost
// ownership race cannot rename another account's desktop.
func (s *Store) RenameOwnedDevice(ctx context.Context, userID, deviceID, name string, now time.Time) error {
	updated, err := s.client.Device.Update().
		Where(device.IDEQ(deviceID), device.OwnerUserIDEQ(userID)).
		SetDeviceName(name).
		SetUpdatedAt(now).
		Save(ctx)
	if err != nil {
		return fmt.Errorf("rename owned device: %w", err)
	}
	if updated == 0 {
		return ErrDeviceNotFound
	}
	return nil
}

// RevokeOwnedDevice invalidates one desktop only when its persisted owner
// matches the caller. The row and all DSH-local sessions are retained.
func (s *Store) RevokeOwnedDevice(ctx context.Context, userID, deviceID string, now time.Time) error {
	updated, err := s.client.Device.Update().
		Where(device.IDEQ(deviceID), device.OwnerUserIDEQ(userID)).
		SetDeviceTokenHash("").
		SetPairingTokenHash("").
		ClearPairingExpiresAt().
		SetStatus("revoked").
		SetUpdatedAt(now).
		Save(ctx)
	if err != nil {
		return fmt.Errorf("revoke owned device: %w", err)
	}
	if updated == 0 {
		return ErrDeviceNotFound
	}
	return nil
}

// MobileDevicesForUser lists only login devices owned by one account.
func (s *Store) MobileDevicesForUser(ctx context.Context, userID string) ([]MobileDeviceRecord, error) {
	records, err := s.client.MobileDevice.Query().
		Where(mobiledevice.UserIDEQ(userID)).
		Order(ent.Desc(mobiledevice.FieldCreatedAt)).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("list personal mobile devices: %w", err)
	}
	result := make([]MobileDeviceRecord, 0, len(records))
	for _, record := range records {
		result = append(result, toMobileDeviceRecord(record))
	}
	return result, nil
}

// RevokeMobileDeviceForUser invalidates a login device only when both its id
// and persisted owning user match. Other accounts receive the same not-found
// result as an unknown id.
func (s *Store) RevokeMobileDeviceForUser(ctx context.Context, userID, mobileDeviceID string, now time.Time) error {
	updated, err := s.client.MobileDevice.Update().
		Where(mobiledevice.IDEQ(mobileDeviceID), mobiledevice.UserIDEQ(userID)).
		SetStatus(mobiledevice.StatusRevoked).
		SetAccessTokenHash("").
		SetRefreshTokenHash("").
		SetPreviousRefreshTokenHash("").
		ClearAccessExpiresAt().
		ClearRefreshExpiresAt().
		ClearPreviousRefreshExpiresAt().
		SetRevokedAt(now).
		SetUpdatedAt(now).
		Save(ctx)
	if err != nil {
		return fmt.Errorf("revoke personal mobile device: %w", err)
	}
	if updated == 0 {
		return ErrMobileDeviceNotFound
	}
	return nil
}

// MobileWorkspaceVisibility returns explicitly stored preferences for one user
// and device. Missing rows mean visible=true; callers must still enforce grants.
func (s *Store) MobileWorkspaceVisibility(ctx context.Context, userID, deviceID string) (map[string]bool, error) {
	records, err := s.client.MobileWorkspacePreference.Query().
		Where(
			mobileworkspacepreference.UserIDEQ(userID),
			mobileworkspacepreference.DeviceIDEQ(deviceID),
		).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("load mobile workspace visibility: %w", err)
	}
	result := make(map[string]bool, len(records))
	for _, record := range records {
		result[record.WorkspaceID] = record.Visible
	}
	return result, nil
}

// SetMobileWorkspaceVisibility upserts a preference namespaced by the actor.
// Authorization is checked by the Server against current desktop grants and
// owner/policy access before calling this method; visibility itself grants nothing.
func (s *Store) SetMobileWorkspaceVisibility(ctx context.Context, userID, deviceID, workspaceID string, visible bool, now time.Time) error {
	if err := s.client.MobileWorkspacePreference.Create().
		SetUserID(userID).
		SetDeviceID(deviceID).
		SetWorkspaceID(workspaceID).
		SetVisible(visible).
		SetUpdatedAt(now).
		OnConflictColumns(
			mobileworkspacepreference.FieldUserID,
			mobileworkspacepreference.FieldDeviceID,
			mobileworkspacepreference.FieldWorkspaceID,
		).
		UpdateNewValues().
		Exec(ctx); err != nil {
		return fmt.Errorf("set mobile workspace visibility: %w", err)
	}
	return nil
}
