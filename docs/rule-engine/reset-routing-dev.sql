-- 仅限开发环境。先停止后端，确认当前数据库，再执行本脚本。
-- 清空支付路由规则及关联日志。重启后端后由 GORM 创建新表。
DROP TABLE IF EXISTS pay_routing_rule_condition;
DROP TABLE IF EXISTS pay_routing_rule_order_log;
DROP TABLE IF EXISTS pay_routing_rule_log;
DROP TABLE IF EXISTS pay_routing_rule;
