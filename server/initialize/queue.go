package initialize

import (
	"cmp"
	"net/url"
	"os"
	"strings"

	"github.com/lihongsheng/pay-gateway/config"
	"github.com/lihongsheng/pay-gateway/global"
	"github.com/lihongsheng/pay-gateway/plugin/payment/consumer"
	"github.com/lihongsheng/pay-gateway/queue"
)

func InitQueue() error {
	broker, err := openQueue(*global.Cfg)
	if err == nil {
		global.Broker = broker
	}
	return err
}

func openQueue(cfg config.Config) (queue.Broker, error) {
	addr := cfg.RabbitMQ.URL
	if host := os.Getenv("RABBITMQ_HOST"); host != "" && !cfg.RabbitMQ.Explicit {
		u := url.URL{Scheme: "amqp", Host: host, Path: "/", User: url.UserPassword(os.Getenv("RABBITMQ_USER"), os.Getenv("RABBITMQ_PASSWORD"))}
		addr = u.String()
	}
	driver := cmp.Or(os.Getenv("QUEUE_DRIVER"), cfg.Queue.Driver)
	if cfg.RabbitMQ.Explicit {
		driver = "rabbitmq"
	}
	if driver == "" && addr != "" {
		driver = "rabbitmq"
	}
	if driver == "" {
		return nil, nil
	}
	t := cfg.Plugin.PaymentConfig.Topic
	bindings := []queue.Binding{
		{Topic: t.PaymentCallback, Group: consumer.PaymentCallback.GroupName(), Handler: consumer.PaymentCallback},
		{Topic: t.RefundCallback, Group: consumer.RefundCallback.GroupName(), Handler: consumer.RefundCallback},
		{Topic: t.PaymentStatus, Group: consumer.RouterStatisticsConsumer.GroupName(), Handler: consumer.RouterStatisticsConsumer},
		{Topic: t.PaymentStatus, Group: consumer.TradeStatistics.GroupName(), Handler: consumer.TradeStatistics},
		{Topic: t.PaymentStatus, Group: consumer.OrderTotalStatistics.GroupName(), Handler: consumer.OrderTotalStatistics},
		{Topic: t.PaymentStatus, Group: consumer.MchTotalStatistics.GroupName(), Handler: consumer.MchTotalStatistics},
		{Topic: t.RefundStatus, Group: consumer.RefundStatistics.GroupName(), Handler: consumer.RefundStatistics},
		{Topic: t.UserLimit, Group: consumer.UserLimitConsumer.GroupName(), Handler: consumer.UserLimitConsumer},
		{Topic: t.PaymentStatus, Group: consumer.PaymentGenNotifyHandler.GroupName(), Handler: consumer.PaymentGenNotifyHandler},
		{Topic: t.RefundStatus, Group: consumer.RefundGenNotifyHandler.GroupName(), Handler: consumer.RefundGenNotifyHandler},
		{Topic: t.PaymentNotifyRetry, Group: consumer.PaymentNotifyHandler.GroupName(), Handler: consumer.PaymentNotifyHandler},
		{Topic: t.RefundNotifyRetry, Group: consumer.RefundNotifyHandler.GroupName(), Handler: consumer.RefundNotifyHandler},
		{Topic: t.PaymentStatus, Group: consumer.PaymentGenExpire.GroupName(), Handler: consumer.PaymentGenExpire},
	}
	names := cfg.RocketMQ.NameServers
	if env := os.Getenv("ROCKETMQ_NAMESERVERS"); env != "" {
		names = strings.Split(env, ",")
	}
	return queue.Open(queue.Options{
		Driver: driver, Namespace: cfg.Env.String(), RabbitURL: addr,
		Rocket: queue.RocketOptions{NameServers: names, AccessKey: cmp.Or(os.Getenv("ROCKETMQ_ACCESS_KEY"), cfg.RocketMQ.AccessKey), SecretKey: cmp.Or(os.Getenv("ROCKETMQ_SECRET_KEY"), cfg.RocketMQ.SecretKey)},
	}, bindings)
}
