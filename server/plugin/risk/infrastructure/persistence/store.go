package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/risk/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/risk/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct{ DB *gorm.DB }

// policyDefinition 读取旧版规则时只转换引擎标识，保留条件和动作，不改写数据库。
func policyDefinition(raw json.RawMessage) (json.RawMessage, error) {
	var header struct {
		Engine  string `json:"engine"`
		Version string `json:"engineVersion"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return nil, err
	}
	if header.Engine != "grule" || header.Version != "v1" {
		return raw, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	doc["engine"] = json.RawMessage(`"expr"`)
	return json.Marshal(doc)
}

func (s Store) List(ctx context.Context, m, a string) ([]entity.Policy, error) {
	query := s.DB.WithContext(ctx)
	// 管理端留空可列出全部策略。订单检查必须同时匹配商户、应用和启用状态。
	if m != "" || a != "" {
		query = query.Where("merchant=? AND app=? AND enabled=?", m, a, true)
	}
	var rows []model.Policy
	if err := query.Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]entity.Policy, 0, len(rows))
	for _, p := range rows {
		definition, err := policyDefinition(json.RawMessage(p.Definition))
		if err != nil {
			return nil, err
		}
		out = append(out, entity.Policy{ID: p.ID, Name: p.Name, App: p.App, Merchant: p.Merchant, Enabled: p.Enabled, Version: p.Version, Definition: definition})
	}
	return out, nil
}
func changed(tx *gorm.DB) error {
	if tx.Error != nil {
		return tx.Error
	}
	// 条件更新未命中通常表示版本或状态已变化，不能把零行更新当作成功。
	if tx.RowsAffected != 1 {
		return errors.New("记录状态已变化，请刷新后重试")
	}
	return nil
}
func (s Store) Save(ctx context.Context, p entity.Policy) error {
	if p.ID == 0 {
		return s.DB.WithContext(ctx).Create(&model.Policy{Merchant: p.Merchant, App: p.App, Name: p.Name, Version: 1, Definition: string(p.Definition)}).Error
	}
	// 只有归属和版本仍一致的停用策略可以编辑，更新内容时同步推进版本。
	return changed(s.DB.WithContext(ctx).Model(&model.Policy{}).Where("id=? AND version=? AND merchant=? AND app=? AND enabled=?", p.ID, p.Version, p.Merchant, p.App, false).Updates(map[string]any{"name": p.Name, "definition": string(p.Definition), "version": p.Version + 1}))
}
func (s Store) Toggle(ctx context.Context, id, version uint, on bool) error {
	return changed(s.DB.WithContext(ctx).Model(&model.Policy{}).Where("id=? AND version=? AND enabled=?", id, version, !on).Updates(map[string]any{"enabled": on, "version": version + 1}))
}
func caseToEntity(c *model.Case) (*entity.Case, error) {
	v := &entity.Case{PreviousID: c.PreviousID, ID: c.ID, Merchant: c.Merchant, App: c.App, OrderNo: c.OrderNo, AmountMinor: c.AmountMinor, Currency: c.Currency, Country: c.Country, Device: c.Device, Status: c.Status, Reason: c.Reason, CreatedAt: c.CreatedAt, ReviewedAt: c.ReviewedAt, Reviewer: c.Reviewer}
	if err := json.Unmarshal([]byte(c.Decision), &v.Decision); err != nil {
		return nil, err
	}
	return v, nil
}
func (s Store) Lookup(ctx context.Context, q rules.RiskRequest) (*entity.Case, error) {
	var row model.Case
	tx := s.DB.WithContext(ctx).Where("merchant=? AND app=? AND order_no=?", q.Merchant, q.App, q.OrderNo).Order("id DESC").Limit(1).Find(&row)
	if tx.Error != nil || tx.RowsAffected == 0 {
		return nil, tx.Error
	}
	return caseToEntity(&row)
}
func (s Store) Record(ctx context.Context, c entity.Case) (*entity.Case, error) {
	data, err := json.Marshal(c.Decision)
	if err != nil {
		return nil, err
	}
	row := model.Case{PreviousID: c.PreviousID, Merchant: c.Merchant, App: c.App, OrderNo: c.OrderNo, AmountMinor: c.AmountMinor, Currency: c.Currency, Country: c.Country, Device: c.Device, Status: c.Status, Reason: c.Reason, Decision: string(data)}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 锁住前一条记录再决定能否替换，避免并发复核已驳回的订单被重新挂起。
		if c.PreviousID != 0 {
			var prior model.Case
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND merchant=? AND app=? AND order_no=?", c.PreviousID, c.Merchant, c.App, c.OrderNo).First(&prior).Error; err != nil {
				return err
			}
			if prior.Status == entity.CaseStatusRejected || prior.Status == entity.CaseStatusDenied {
				return nil
			}
			if prior.Status == entity.CaseStatusPending {
				if err := tx.Model(&prior).Update("status", "superseded").Error; err != nil {
					return err
				}
			}
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
	})
	if err != nil {
		return nil, err
	}
	// 插入可能因唯一键冲突被忽略，事务结束后重新查询最新的有效结论。
	return s.Lookup(ctx, rules.RiskRequest{Merchant: c.Merchant, App: c.App, OrderNo: c.OrderNo})
}
func (s Store) Cases(ctx context.Context, keyword string, page int) ([]entity.Case, int64, error) {
	query := s.DB.WithContext(ctx).Model(&model.Case{})
	if keyword != "" {
		query = query.Where("order_no LIKE ? OR merchant=? OR app=?", "%"+keyword+"%", keyword, keyword)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.Case
	if err := query.Order("id DESC").Offset((page - 1) * 20).Limit(20).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]entity.Case, 0, len(rows))
	for i := range rows {
		c, err := caseToEntity(&rows[i])
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *c)
	}
	return out, total, nil
}
func (s Store) Review(ctx context.Context, id, user uint, status string) error {
	if user == 0 || status != entity.CaseStatusApproved && status != entity.CaseStatusRejected {
		return errors.New("复核参数无效")
	}
	// 将待复核状态写入更新条件，只有首个成功提交的复核人能改变结论。
	return changed(s.DB.WithContext(ctx).Model(&model.Case{}).Where("id=? AND status=?", id, entity.CaseStatusPending).Updates(map[string]any{"status": status, "reviewer": user, "reviewed_at": time.Now()}))
}
