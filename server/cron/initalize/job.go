package initalize

import (
	"context"
	"github.com/lihongsheng/pay-gateway/cron"
	"github.com/lihongsheng/pay-gateway/global"
	log2 "github.com/lihongsheng/pay-gateway/log"
	job1 "github.com/lihongsheng/pay-gateway/plugin/payment/cron"
	"time"
)

// 首次安装时插件服务尚未创建，任务执行前再获取当前实例。
func paymentJob(run func(*job1.Handler, context.Context) error) cron.JobFun {
	return func(ctx context.Context) error {
		if !global.Installed.Load() || global.Redis == nil {
			return nil
		}
		return run(job1.NewJob(), ctx)
	}
}

func GetCronJobs() []cron.Job {
	return []cron.Job{
		{Spec: "@every 1s", JobName: "投递支付及退款状态", Job: paymentJob((*job1.Handler).DispatchOrders), MaxExecTime: 30 * time.Second},
		{
			Spec:        "0 30 1 * * *", // 每天凌晨 1 点执行
			JobName:     "删除时间记录",
			Job:         paymentJob((*job1.Handler).DeleteEventRecord),
			MaxExecTime: 2 * time.Minute,
		},
		{
			Spec:        "0 10 2 * * 1", // 每周一凌晨2点执行
			JobName:     "删除请求日志",
			Job:         paymentJob((*job1.Handler).DeletePaymentRequestLog),
			MaxExecTime: 2 * time.Minute,
		},
		{
			Spec:        "0 15 2 * * *", // 每天凌晨2点执行
			JobName:     "删除通知日志",
			Job:         paymentJob((*job1.Handler).DeleteNotifyRecord),
			MaxExecTime: 2 * time.Minute,
		},
		// 仅补发逾期通知，常规重试由 消息队列延迟投递
		{
			Spec:        "@every 2m",
			JobName:     "通知三方支付订单",
			Job:         paymentJob((*job1.Handler).CronPaymentPushNotifyHandler),
			MaxExecTime: time.Hour,
		},
		// 仅补发逾期通知，常规重试由 消息队列延迟投递
		{
			Spec:        "@every 2m",
			JobName:     "通知三方退款订单",
			Job:         paymentJob((*job1.Handler).CronRefundPushNotifyHandler),
			MaxExecTime: time.Hour,
		},
		{
			Spec:        "0 0 1 * * *", // 每天凌晨1点执行
			JobName:     "删除通知记录",
			Job:         paymentJob((*job1.Handler).DeleteNotifyRecord),
			MaxExecTime: 2 * time.Minute,
		},
		{
			Spec:        "@every 30m", // 每12个小时执行一次
			JobName:     "删除订单过期记录",
			Job:         paymentJob((*job1.Handler).DeleteExpireRecord),
			MaxExecTime: 2 * time.Minute,
		},
		{
			Spec:        "@every 10m", // 每10分钟执行一次
			JobName:     "支付订单过期处理",
			Job:         paymentJob((*job1.Handler).PaymentExpireRecordJob),
			MaxExecTime: time.Hour,
		},
		{
			Spec:        "0 30 2 1 * *", // 每月凌晨2点执行
			JobName:     "支付订单过期处理",
			Job:         paymentJob((*job1.Handler).DeleteExpireRouterRecord),
			MaxExecTime: time.Hour,
		},
	}
}

func TestJob(ctx context.Context) error {
	log2.Info("TestJob", "time", time.Now())
	return nil
}
