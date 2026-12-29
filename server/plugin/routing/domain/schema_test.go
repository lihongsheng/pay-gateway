package domain

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/stretchr/testify/require"
)

// 使用独立的损坏资源，不修改共享引擎内嵌的规则定义。
func TestMalformedEditorDefinition(t *testing.T) {
	require.Panics(t, func() { mustDecodeDefinition([]byte("{")) })
}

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
