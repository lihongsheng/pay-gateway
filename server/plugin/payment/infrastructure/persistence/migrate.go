package persistence

import (
	_ "embed"
	"fmt"
	"gorm.io/gorm"
	"strings"
)

//go:embed 001_order_indexes.sql
var orderIndexes string

// 在 AutoMigrate 完成后检查索引，遇到冲突时返回错误，不自动合并或删除历史订单。
func EnsureOrderIndexes(db *gorm.DB) error {
	for _, line := range strings.Split(strings.TrimSpace(orderIndexes), "\n") {
		sql := strings.TrimSuffix(strings.TrimSpace(line), ";")
		if sql == "" {
			continue
		}
		head, cols, ok := strings.Cut(sql, " (")
		fields := strings.Fields(head)
		if !ok || len(fields) < 5 {
			return fmt.Errorf("invalid migration: %s", sql)
		}
		table, name := fields[len(fields)-1], fields[len(fields)-3]
		unique := strings.HasPrefix(sql, "CREATE UNIQUE")
		if db.Migrator().HasIndex(table, name) {
			// 仅索引同名不能保证幂等约束生效，还要核对唯一性、完整列和字段顺序。
			if unique && db.Dialector.Name() == "mysql" {
				var found int64
				err := db.Raw("SELECT COUNT(*) FROM (SELECT index_name FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name=? AND index_name=? AND non_unique=0 AND sub_part IS NULL GROUP BY index_name HAVING GROUP_CONCAT(column_name ORDER BY seq_in_index)=?) idx", table, name, strings.TrimSuffix(cols, ")")).Scan(&found).Error
				if err != nil {
					return err
				}
				if found != 1 {
					return fmt.Errorf("incompatible order index %s", name)
				}
			}
			continue
		}
		// 创建订单唯一索引前检查业务键，遇到空值时中止并交由维护者修复数据。
		if unique && table != "event_process_record" {
			var n int64
			key := strings.TrimSuffix(strings.Split(cols, ",")[2], ")")
			if err := db.Table(table).Where("COALESCE(TRIM(mch_no),'')='' OR COALESCE(TRIM(app_no),'')='' OR COALESCE(TRIM(" + key + "),'')=''").Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("%s: %d invalid business keys; repair before migration", table, n)
			}
		}
		if db.Dialector.Name() == "mysql" {
			sql += " ALGORITHM=INPLACE LOCK=NONE"
		}
		if err := db.Exec(sql).Error; err != nil {
			return fmt.Errorf("create %s: %w", name, err)
		}
	}
	if db.Dialector.Name() == "mysql" {
		for _, t := range []string{"payment_order", "refund_order"} {
			name := "ck_" + t + "_key"
			var n int64
			if err := db.Raw("SELECT COUNT(*) FROM information_schema.table_constraints WHERE table_schema=DATABASE() AND table_name=? AND constraint_name=?", t, name).Scan(&n).Error; err != nil {
				return err
			}
			if n == 0 {
				key := "order_no"
				if t == "refund_order" {
					key = "refund_no"
				}
				if err := db.Exec("ALTER TABLE " + t + " ADD CONSTRAINT " + name + " CHECK (mch_no IS NOT NULL AND CHAR_LENGTH(TRIM(mch_no))>0 AND CHAR_LENGTH(TRIM(app_no))>0 AND CHAR_LENGTH(TRIM(" + key + "))>0)").Error; err != nil {
					return err
				}
			}
		}
	}
	return nil
}
