package application

import (
	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"strings"
	"testing"
)

func TestAggregateToken(t *testing.T) {
	cfg := config.Config{Salt: strings.Repeat("a", 32)}
	token, err := genAggregateToken(dto.AggregateToken{AppNo: "app"}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	result, err := getAggregateToken(token, cfg)
	if err != nil || result.AppNo != "app" {
		t.Fatalf("unexpected result %v %v", result, err)
	}
	if _, err := getAggregateToken("invalid", cfg); err == nil {
		t.Fatal("invalid token accepted")
	}
}
