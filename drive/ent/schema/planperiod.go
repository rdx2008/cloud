package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// PlanPeriod holds a purchasable duration (in months) and its price for a plan.
type PlanPeriod struct {
	ent.Schema
}

func (PlanPeriod) Fields() []ent.Field {
	return []ent.Field{
		field.Int("plan_id"),
		field.Int("months"),
		field.Int64("price_cents"),
		field.Bool("is_active").
			Default(true),
	}
}

func (PlanPeriod) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("plan", Plan.Type).
			Ref("periods").
			Field("plan_id").
			Unique().
			Required(),
	}
}

func (PlanPeriod) Mixin() []ent.Mixin {
	return []ent.Mixin{
		CommonMixin{},
	}
}
