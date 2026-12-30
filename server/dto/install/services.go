package install

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/lihongsheng/pay-gateway/config"
)

// Services 仅接收安装页允许修改的连接参数，密码不通过安装状态接口返回。
type Services struct {
	APIHost  string       `json:"api_host"`           // 后端对外地址，包含协议和可选代理路径
	Redis    RedisInput   `json:"redis"`              // 支付缓存与分布式锁
	RabbitMQ *RabbitInput `json:"rabbitmq,omitempty"` // 留空沿用部署时配置的消息队列
}

type RedisInput struct {
	Addr     string `json:"addr"`     // 主机和端口
	Password string `json:"password"` // 无认证时留空
	DB       int    `json:"db"`       // 逻辑库编号，从 0 开始
}

type RabbitInput struct {
	Addr     string `json:"addr"`     // 主机和端口
	Username string `json:"username"` // AMQP 用户
	Password string `json:"password"` // 原始密码，无需 URL 编码
	VHost    string `json:"vhost"`    // 默认虚拟主机为 /
	TLS      bool   `json:"tls"`      // 使用 AMQPS
}

func validAPIHost(u *url.URL) bool {
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if u.User != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	return u.Port() == "" || validAddr(u.Host)
}

func validAddr(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	n, e := strconv.ParseUint(port, 10, 16)
	return err == nil && host != "" && !strings.ContainsAny(host, " /?#@\\\t\r\n") && e == nil && n > 0
}

// Apply 在配置副本上验证并应用输入。凭据只作为连接参数，错误信息不包含用户输入。
func (s *Services) Apply(cfg *config.Config) error {
	if s == nil {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(s.APIHost))
	if err != nil || !validAPIHost(u) {
		return errors.New("请填写完整的 HTTP 或 HTTPS 后端地址，不含凭据、查询参数和片段")
	}
	if !validAddr(s.Redis.Addr) || s.Redis.DB < 0 {
		return errors.New("请检查 Redis 地址、端口和数据库编号")
	}
	if r := s.RabbitMQ; r != nil {
		if !validAddr(r.Addr) || strings.TrimSpace(r.Username) == "" || r.Password == "" {
			return errors.New("请填写 RabbitMQ 地址、端口、用户名和密码")
		}
		scheme := "amqp"
		if r.TLS {
			scheme = "amqps"
		}
		vhost := r.VHost
		if vhost == "" {
			vhost = "/"
		}
		broker := url.URL{Scheme: scheme, Host: r.Addr, User: url.UserPassword(r.Username, r.Password), Path: "/" + vhost, RawPath: "/" + url.PathEscape(vhost)}
		cfg.RabbitMQ = config.RabbitMQ{Explicit: true, URL: broker.String()}
		cfg.Queue.Driver = "rabbitmq"
	}
	cfg.Plugin.PaymentConfig.ApiHost = strings.TrimRight(u.String(), "/")
	cfg.Redis = config.Redis{Enable: true, Addr: s.Redis.Addr, Password: s.Redis.Password, DB: s.Redis.DB}
	return nil
}
