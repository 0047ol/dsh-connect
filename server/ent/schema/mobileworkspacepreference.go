package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// MobileWorkspacePreference stores one account's display preference for one
// desktop workspace. It is intentionally separate from Connector grants in
// Device.workspaces: hiding a workspace never changes desktop authorization.
type MobileWorkspacePreference struct {
	ent.Schema
}

func (MobileWorkspacePreference) Fields() []ent.Field {
	return []ent.Field{
		field.String("user_id").NotEmpty().Immutable(),
		field.String("device_id").NotEmpty().Immutable(),
		field.String("workspace_id").NotEmpty().Immutable(),
		field.Bool("visible").Default(true),
		field.Time("updated_at").
			Default(time.Now).
			UpdateDefault(time.Now),
	}
}

func (MobileWorkspacePreference) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "device_id", "workspace_id").Unique(),
		index.Fields("user_id", "device_id"),
	}
}
