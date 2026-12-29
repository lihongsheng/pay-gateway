package persistence

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type routerRepoImpl struct {
	db  *gorm.DB
	rdb *redis.Client
}

func NewRouterRepo(db *gorm.DB, rdb *redis.Client) repo.RouterRepo {
	return &routerRepoImpl{db: db, rdb: rdb}
}

func (r *routerRepoImpl) UpdateCache(ctx context.Context, appNo string, t time.Time) error {
	var app []*model.RouterAccountStatistic
	err := r.db.WithContext(ctx).Where("app_no = ? and statistic_date = ?", appNo, t.Format("2006-01-02")).Find(&app).Error
	if err != nil {
		return err
	}
	key := r.getCacheKey(appNo, t)
	if len(app) > 0 {
		cache, err := json.Marshal(app)
		if err != nil {
			log.WithCtx(ctx).Error("MarshalCacheUpdateRouterCache", zap.Error(err), zap.String("cacheKey", key), zap.String("appNO", appNo), zap.Time("statisticDate", t))
			return err
		}
		return r.rdb.Set(ctx, key, string(cache), enum.RouterStatisticCacheExpire).Err()
	}
	return nil
}

func (r *routerRepoImpl) DeleteByDate(ctx context.Context, t time.Time) error {
	return r.db.WithContext(ctx).Where("statistic_date < ?", t.Format("2006-01-02")).Delete(&model.RouterAccountStatistic{}).Error
}

func (r *routerRepoImpl) GetAppRouterStatisticFromCache(ctx context.Context, appNo string, t time.Time) ([]*model.RouterAccountStatistic, error) {
	var app []*model.RouterAccountStatistic
	key := r.getCacheKey(appNo, t)

	cacheStr, err := r.rdb.Get(ctx, key).Result()
	if err != nil && err != redis.Nil {
		log.WithCtx(ctx).Error("GetAppRouterStatisticFromCacheError", zap.Error(err), zap.String("appNO", appNo))
	}
	if cacheStr != "" && json.Unmarshal([]byte(cacheStr), &app) == nil && app != nil {
		return app, nil
	}
	app = nil
	err = r.db.WithContext(ctx).Where("app_no = ? and statistic_date = ?", appNo, t.Format("2006-01-02")).Find(&app).Error
	if err != nil {
		return nil, err
	}
	if app != nil {
		cache, err := json.Marshal(app)
		if err != nil {
			log.WithCtx(ctx).Error("MarshalCacheRouterStatistic", zap.Error(err), zap.String("cacheKey", key), zap.String("appNO", appNo))
		} else {
			ttl := enum.RouterStatisticCacheExpire
			// 空结果只缓存一秒，避免当天首笔交易写入后长时间读不到统计值。
			if len(app) == 0 {
				ttl = time.Second
			}
			_ = r.rdb.SetNX(ctx, key, string(cache), ttl)
		}
	}
	return app, nil
}

func (r *routerRepoImpl) getCacheKey(appNo string, t time.Time) string {
	return fmt.Sprintf(enum.RouterStatisticCacheKeys, appNo, t.Format("2006-01-02"))
}

// SaveEvent 在一个事务中记录消费标记并累加指标，重复事件跳过累加，提交成功后清理缓存。
func (r *routerRepoImpl) SaveEvent(ctx context.Context, stats *model.RouterAccountStatistic, id, kind string) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		record := model.EventProcessRecord{EventID: id, EventType: kind, Consumer: "routerStatistics", ProcessedAt: time.Now().Unix()}
		if err := tx.Create(&record).Error; err != nil {
			if IsOrderConflict(err) {
				return nil
			}
			return err
		}
		scoped := *r
		scoped.db = tx
		return scoped.Save(ctx, stats)
	})
	if err == nil {
		r.rdb.Del(ctx, r.getCacheKey(stats.AppNo, stats.StatisticDate))
	}
	return err
}

func (r *routerRepoImpl) Save(ctx context.Context, statics *model.RouterAccountStatistic) error {
	var updates = map[string]interface{}{
		"total_requests":   gorm.Expr("total_requests + ?", statics.TotalRequests),
		"success_requests": gorm.Expr("success_requests + ?", statics.SuccessRequests),
		"failure_requests": gorm.Expr("failure_requests + ?", statics.FailureRequests),
		"success_amount":   gorm.Expr("success_amount + ?", statics.SuccessAmount),
		"updated_at":       time.Now(),
	}
	// 普通交易事件的限制标志为零，不能用它清除同一统计日已经记录的限制。
	if statics.PaymentLimit != 0 {
		updates["payment_limit"] = statics.PaymentLimit
	}
	if statics.UserLimit != 0 {
		updates["user_limit"] = statics.UserLimit
	}
	// 使用 GORM 的 OnConflict 子句实现插入或更新，并累加 total_requests
	result := r.db.WithContext(ctx).Clauses(
		clause.OnConflict{
			Columns: []clause.Column{
				{Name: "app_no"},
				{Name: "account_no"},
				{Name: "statistic_date"},
			},
			DoUpdates: clause.Assignments(updates),
		},
	).Save(statics)
	r.rdb.Del(ctx, r.getCacheKey(statics.AppNo, statics.StatisticDate))
	return result.Error
}
