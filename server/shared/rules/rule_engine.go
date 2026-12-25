package rules

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

const MaxDepth = 10

// RuleEngine compiles typed conditions and supports the original editor tree API.
type RuleEngine struct{ fields map[string][]string }

func NewRuleEngine(fields map[string][]string) *RuleEngine { return &RuleEngine{fields: fields} }

// Validate 验证规则 JSON 结构合法性
func (e *RuleEngine) Validate(ruleJson map[string]any, depth int) error {
	if depth > MaxDepth {
		return fmt.Errorf("规则嵌套深度超过限制（最大 %d 层）", MaxDepth)
	}

	// 顶层必须有 condition 和 rules
	conditionVal, hasCondition := ruleJson["condition"]
	rulesVal, hasRules := ruleJson["rules"]
	if !hasCondition || !hasRules {
		return fmt.Errorf("规则必须包含 condition 和 rules 字段")
	}

	condition := strings.ToUpper(fmt.Sprintf("%v", conditionVal))
	if condition != "AND" && condition != "OR" {
		return fmt.Errorf("condition 必须为 AND 或 OR")
	}

	rules, ok := rulesVal.([]any)
	if !ok || len(rules) == 0 {
		return fmt.Errorf("rules 必须为非空数组")
	}

	for i, rule := range rules {
		ruleMap, ok := rule.(map[string]any)
		if !ok {
			return fmt.Errorf("rules[%d] 必须为对象", i)
		}

		if _, hasSubCondition := ruleMap["condition"]; hasSubCondition {
			// 递归验证子条件组
			if err := e.Validate(ruleMap, depth+1); err != nil {
				return err
			}
		} else {
			// 验证叶子条件
			if err := e.validateLeaf(ruleMap, i); err != nil {
				return err
			}
		}
	}

	return nil
}

// Evaluate evaluates a validated editor tree against a caller-supplied context.
func (e *RuleEngine) Evaluate(tree map[string]any, input map[string]any) bool {
	return e.evaluateRule(tree, input)
}

// evaluateRule 递归评估规则，返回 bool
func (e *RuleEngine) evaluateRule(ruleJson map[string]any, context map[string]any) bool {
	conditionRaw, _ := ruleJson["condition"]
	conditionStr, _ := conditionRaw.(string)
	or := strings.EqualFold(conditionStr, "OR")

	rulesVal, _ := ruleJson["rules"]
	rules, _ := rulesVal.([]any)

	var results []bool
	for _, rule := range rules {
		ruleMap, ok := rule.(map[string]any)
		if !ok {
			continue
		}
		if _, hasSubCondition := ruleMap["condition"]; hasSubCondition {
			results = append(results, e.evaluateRule(ruleMap, context))
		} else {
			results = append(results, e.evaluateLeaf(ruleMap, context))
		}
	}

	for _, v := range results {
		if v == or {
			return or
		}
	}
	return !or && len(results) > 0
}

// validateLeaf 验证叶子条件节点
func (e *RuleEngine) validateLeaf(rule map[string]any, index int) error {
	idVal, _ := rule["id"]
	id, _ := idVal.(string)
	if id == "" {
		return fmt.Errorf("rules[%d] 缺少 id 字段", index)
	}

	allowed, ok := e.fields[id]
	if !ok {
		return fmt.Errorf("rules[%d].id='%s' 不是合法的字段", index, id)
	}

	opVal, _ := rule["operator"]
	op, _ := opVal.(string)
	if op == "" {
		return fmt.Errorf("rules[%d] 缺少 operator 字段", index)
	}

	if !slices.Contains(allowed, op) {
		return fmt.Errorf("操作符 %q 不适用于字段 %q", op, id)
	}
	// 数值操作符需要 value 可转为数字
	if op == "less" || op == "less_or_equal" || op == "greater" || op == "greater_or_equal" {
		valueVal, hasValue := rule["value"]
		if hasValue {
			valueStr := fmt.Sprintf("%v", valueVal)
			if valueStr != "" {
				if _, err := strconv.ParseFloat(valueStr, 64); err != nil {
					return fmt.Errorf("rules[%d].value 必须为数字（字段: %s）", index, id)
				}
			}
		}
	}

	return nil
}

// evaluateLeaf 执行叶子条件比较
func (e *RuleEngine) evaluateLeaf(rule map[string]any, context map[string]any) bool {
	fieldId, _ := rule["id"].(string)
	operator, _ := rule["operator"].(string)
	expected := rule["value"]
	actual, _ := context[fieldId]

	switch operator {
	case "equal":
		return compareEqual(actual, expected)
	case "not_equal":
		return !compareEqual(actual, expected)
	case "less":
		return compareLess(actual, expected)
	case "less_or_equal":
		return compareLessOrEqual(actual, expected)
	case "greater":
		return compareGreater(actual, expected)
	case "greater_or_equal":
		return compareGreaterOrEqual(actual, expected)
	case "in":
		return compareIn(actual, expected)
	case "not_in":
		return !compareIn(actual, expected)
	case "is_null":
		return actual == nil || toString(actual) == ""
	case "is_not_null":
		return actual != nil && toString(actual) != ""
	case "contains":
		return strings.Contains(toString(actual), toString(expected))
	case "not_contains":
		return !strings.Contains(toString(actual), toString(expected))
	case "begins_with":
		return strings.HasPrefix(toString(actual), toString(expected))
	case "ends_with":
		return strings.HasSuffix(toString(actual), toString(expected))
	default:
		return false
	}
}

// ─── 比较函数 ───────────────────────────────────────────

func compareEqual(actual, expected any) bool {
	actualStr := toString(actual)
	if actual == nil || actualStr == "" {
		expectedStr := toString(expected)
		return expected == nil || expectedStr == ""
	}

	actualNum, actualIsNum := toFloat64(actual)
	expectedNum, expectedIsNum := toFloat64(expected)
	if actualIsNum && expectedIsNum {
		return actualNum == expectedNum
	}

	return strings.ToUpper(actualStr) == strings.ToUpper(toString(expected))
}

func compareLess(actual, expected any) bool {
	a, aOk := toFloat64(actual)
	b, bOk := toFloat64(expected)
	return aOk && bOk && a < b
}

func compareLessOrEqual(actual, expected any) bool {
	a, aOk := toFloat64(actual)
	b, bOk := toFloat64(expected)
	return aOk && bOk && a <= b
}

func compareGreater(actual, expected any) bool {
	a, aOk := toFloat64(actual)
	b, bOk := toFloat64(expected)
	return aOk && bOk && a > b
}

func compareGreaterOrEqual(actual, expected any) bool {
	a, aOk := toFloat64(actual)
	b, bOk := toFloat64(expected)
	return aOk && bOk && a >= b
}

func compareIn(actual, expected any) bool {
	actualStr := toString(actual)
	if actual == nil || actualStr == "" {
		return false
	}

	var values []string
	switch v := expected.(type) {
	case []any:
		for _, item := range v {
			values = append(values, toString(item))
		}
	case string:
		for _, s := range strings.Split(v, ",") {
			values = append(values, strings.TrimSpace(s))
		}
	default:
		values = []string{toString(expected)}
	}

	actualNum, actualIsNum := toFloat64(actual)
	for _, v := range values {
		vNum, vIsNum := toFloat64(v)
		if actualIsNum && vIsNum {
			if actualNum == vNum {
				return true
			}
		} else if strings.ToUpper(actualStr) == strings.ToUpper(v) {
			return true
		}
	}

	return false
}

// ─── 工具函数 ───────────────────────────────────────────

func toString(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	case float64:
		if val == math.Trunc(val) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case bool:
		return strconv.FormatBool(val)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func toFloat64(v any) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	case string:
		f, err := strconv.ParseFloat(val, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

// compile implements three-valued logic for validated builtin rules and incomplete Expr input.
func (e RuleEngine) compile(n Node) (Predicate, error) {
	if n.Condition == "" {
		return compileBuiltin(n)
	}
	children := make([]Predicate, 0, len(n.Rules))
	for _, c := range n.Rules {
		p, err := e.compile(c)
		if err != nil {
			return nil, err
		}
		children = append(children, p)
	}
	decisive, otherwise := Miss, Hit
	if n.Condition == "OR" {
		decisive, otherwise = Hit, Miss
	}
	return func(ctx context.Context, f InputCtx) (Status, []string, error) {
		var missing []string
		for _, child := range children {
			s, fields, err := child(ctx, f)
			if err != nil {
				return Failed, nil, err
			}
			if s == decisive {
				return s, nil, nil
			}
			if s == Unknown {
				for _, field := range fields {
					if !slices.Contains(missing, field) {
						missing = append(missing, field)
					}
				}
			}
		}
		if len(missing) > 0 {
			return Unknown, missing, nil
		}
		return otherwise, nil, nil
	}, nil
}
