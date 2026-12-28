package domain

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/stretchr/testify/require"
)

func TestEditorFieldsAndOperators(t *testing.T) {
	s := NewRuleSchemaService().GetSchema()
	require.Equal(t, entity.DefaultChannelWeight, s.DefaultChannelWeight)
	require.NotEmpty(t, s.DefinitionSchema)
	require.NotEmpty(t, s.Operators)
	require.NotEmpty(t, s.Conditions)
	require.NotEmpty(t, s.RuleStatusOptions)
	var ids []string
	for _, field := range s.Fields {
		ids = append(ids, field.ID)
		require.Contains(t, field.Operators, "in")
		require.Contains(t, field.Operators, "not_in")
	}
	require.Subset(t, ids, []string{"country", "currency", "device", "payment_method", "order_amount_minor"})
	require.NotContains(t, ids, "account.[].day_order")
}
