package initialize

import (
	"sync"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin"
	"gorm.io/gorm/schema"
)

// Check the actual models handed to the installer, without connecting to a database.
func TestPluginModels(t *testing.T) {
	var cache sync.Map
	owners := make(map[string]string)
	for _, p := range plugin.All() {
		want := "github.com/lihongsheng/pay-gateway/plugin/" + p.Name() + "/repo/model"
		for _, value := range p.Models() {
			record, err := schema.Parse(value, &cache, schema.NamingStrategy{})
			if err != nil {
				t.Errorf("%s: %T: %v", p.Name(), value, err)
				continue
			}
			if got := record.ModelType.PkgPath(); got != want {
				t.Errorf("%s: model %s defined in %s, want %s", record.Table, record.Name, got, want)
			}
			if previous, ok := owners[record.Table]; ok {
				t.Errorf("table %s registered twice by %s and %s", record.Table, previous, p.Name())
			}
			owners[record.Table] = p.Name()
		}
	}
	for table, owner := range map[string]string{
		"plugin_example_notes": "example", "payment_order_outbox": "payment",
		"risk_policies": "risk", "risk_cases": "risk",
		"pay_routing_rule": "routing", "pay_routing_rule_condition": "routing",
		"pay_routing_rule_log": "routing", "pay_routing_rule_order_log": "routing",
	} {
		if owners[table] != owner {
			t.Errorf("%s must register table %s", owner, table)
		}
	}
}
