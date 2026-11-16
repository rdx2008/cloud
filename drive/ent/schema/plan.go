package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// Plan holds the schema definition for a sellable plan. A plan applies a user group while it is active.
type Plan struct {
	ent.Schema
}

func (Plan) Fields() []ent.Field {
	return []ent.Field{
		field.String("name"),
		field.Text("description").
			Optional(),
		field.Int("group_id"),
		field.Bool("is_active").
			Default(true),
		field.Int("sort_order").
			Default(0),
	}
}

func (Plan) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("periods", PlanPeriod.Type),
	}
}

func (Plan) Mixin() []ent.Mixin {
	return []ent.Mixin{
		CommonMixin{},
	}
}
