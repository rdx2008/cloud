package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// Order holds one invoice for a plan period. Amounts are integer cents (BRL).
type Order struct {
	ent.Schema
}

func (Order) Fields() []ent.Field {
	return []ent.Field{
		field.Int("user_id"),
		field.Int("plan_id"),
		field.Int("period_id"),
		field.Enum("kind").
			Values("new", "renewal", "change"),
		field.Int("months"),
		field.Int64("amount_cents"),
		field.Int64("credit_cents").
			Default(0),
		field.Enum("status").
			Values("pending", "paid", "expired", "cancelled", "refunded").
			Default("pending"),
		field.String("asaas_payment_id").
			Optional().
			Nillable().
			Unique(),
		field.String("payment_url").
			Optional(),
		field.Time("due_date"),
		field.Time("paid_at").
			Optional().
			Nillable(),
		field.Time("period_start").
			Optional().
			Nillable(),
		field.Time("period_end").
			Optional().
			Nillable(),
	}
}

func (Order) Mixin() []ent.Mixin {
	return []ent.Mixin{
		CommonMixin{},
	}
}
