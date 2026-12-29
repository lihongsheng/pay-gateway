package persistence

import (
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/stretchr/testify/require"
)

// 同一通知批次只能领取一次。所有竞争者都应正常返回，且只有一个领取成功。
func TestConcurrentNotificationClaimHasOneWinner(t *testing.T) {
	db := testkit.SQLite(t, &model.NotifyRecord{})
	store := NewNotifyRepo(db)
	kind := enum.NotifyType_Payment
	row := model.NotifyRecord{
		ID: 1, NotifyType: int64(kind), NotifyStatus: int64(enum.NotifyStatus_Init),
		MchNo: "merchant", AppNo: "app", OutNo: "order", LastNotifyTime: time.Now().Add(-time.Hour),
	}
	require.NoError(t, store.Save(t.Context(), &row))
	// SQLite 使用单连接。这里验证条件更新只能成功一次，MySQL 行锁竞争由集成测试验证。
	const workers = 16
	type result struct {
		claimed bool
		err     error
	}
	results := make(chan result, workers)
	start := make(chan struct{})
	ctx := t.Context()
	for range workers {
		go func() {
			<-start
			ok, err := store.Claim(ctx, row.ID, kind, 0, row.MchNo, row.AppNo, row.OutNo)
			results <- result{ok, err}
		}()
	}
	// 同时释放等待中的任务，汇总每次领取结果，排除数据库报错导致的假成功。
	close(start)
	winners := 0
	for range workers {
		r := <-results
		require.NoError(t, r.err)
		if r.claimed {
			winners++
		}
	}
	require.Equal(t, 1, winners)
}
