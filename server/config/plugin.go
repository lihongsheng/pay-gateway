package config

import (
	cashier "github.com/lihongsheng/pay-gateway/plugin/cashier/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
)

type Plugin struct {
	Cashier       cashier.Config `json:"cashier" mapstructure:"cashier" yaml:"cashier"`
	PaymentConfig config.Config  `json:"payment_config" mapstructure:"payment_config" yaml:"payment_config"`
}
