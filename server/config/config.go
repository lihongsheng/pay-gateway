package config

import (
	"fmt"
	"github.com/lihongsheng/pay-gateway/utils/captcha"
	"github.com/lihongsheng/pay-gateway/utils/jwt/config"

	"github.com/spf13/viper"
)

// Config 服务端总配置
type Config struct {
	App           App             `mapstructure:"app"           json:"app"           yaml:"app"`
	JWT           config.JWT      `mapstructure:"jwt"           json:"jwt"           yaml:"jwt"`
	Log           Log             `mapstructure:"log"           json:"log"           yaml:"log"`
	DB            DB              `mapstructure:"db"            json:"db"            yaml:"db"`
	Redis         Redis           `mapstructure:"redis"         json:"redis"         yaml:"redis"`
	Captcha       captcha.Captcha `mapstructure:"captcha"       json:"captcha"       yaml:"captcha"`
	Install       Install         `mapstructure:"install"       json:"install"       yaml:"install"`
	Upload        Upload          `mapstructure:"upload"        json:"upload"        yaml:"upload"`
	Observability Observability   `mapstructure:"observability" json:"observability" yaml:"observability"`
	Plugin        Plugin          `mapstructure:"plugin"       json:"plugin"       yaml:"plugin"`
	Env           Env             `mapstructure:"env" json:"env" yaml:"env"`
	Queue         Queue           `mapstructure:"queue" json:"queue" yaml:"queue"`
	RocketMQ      RocketMQ        `mapstructure:"rocketmq" json:"-" yaml:"rocketmq"`
	RabbitMQ      RabbitMQ        `mapstructure:"rabbitmq" json:"rabbitmq" yaml:"rabbitmq"`
}
type Queue struct {
	Driver string `mapstructure:"driver" json:"driver" yaml:"driver"`
}
type RocketMQ struct {
	NameServers []string `mapstructure:"nameservers" yaml:"nameservers"`
	AccessKey   string   `mapstructure:"access_key" yaml:"access_key"`
	SecretKey   string   `mapstructure:"secret_key" yaml:"secret_key"`
}
type RabbitMQ struct {
	// Explicit 表示安装向导明确选择自定义地址，优先于 Compose 注入的默认连接。
	Explicit bool   `mapstructure:"explicit" json:"-" yaml:"explicit"`
	URL      string `mapstructure:"url" json:"-" yaml:"url"`
}

type Upload struct {
	Drive      string     `mapstructure:"drive" json:"drive" yaml:"drive"`
	AliyunOSS  AliyunOSS  `mapstructure:"aliyun_oss" json:"aliyun_oss" yaml:"aliyun_oss"`
	TencentCOS TencentCOS `mapstructure:"tencent_cos" json:"tencent_cos" yaml:"tencent_cos"`
	Local      Local      `mapstructure:"local"       json:"local"       yaml:"local"`
}

type Local struct {
	Path string `mapstructure:"path" json:"path" yaml:"path"` // 本地文件存储和访问路径
}

type AliyunOSS struct {
	Endpoint     string `mapstructure:"endpoint" json:"endpoint" yaml:"endpoint"`
	AccessKey    string `mapstructure:"access_key" json:"access_key" yaml:"access_key"`
	AccessSecret string `mapstructure:"access_secret" json:"access_secret" yaml:"access_secret"`
	BucketName   string `mapstructure:"bucket_name" json:"bucket_name" yaml:"bucket_name"`
	BucketUrl    string `mapstructure:"bucket_url" json:"bucket_url" yaml:"bucket_url"`
	BasePath     string `mapstructure:"base_path" json:"base_path" yaml:"base_path"`
}
type TencentCOS struct {
	Bucket     string `mapstructure:"bucket" json:"bucket" yaml:"bucket"`
	Region     string `mapstructure:"region" json:"region" yaml:"region"`
	SecretID   string `mapstructure:"secret_id" json:"secret_id" yaml:"secret_id"`
	SecretKey  string `mapstructure:"secret_key" json:"secret_key" yaml:"secret_key"`
	BaseURL    string `mapstructure:"base_url" json:"base_url" yaml:"base_url"`
	PathPrefix string `mapstructure:"path_prefix" json:"path_prefix" yaml:"path_prefix"`
}

type App struct {
	Name string `mapstructure:"name" json:"name" yaml:"name"`
	Mode string `mapstructure:"mode" json:"mode" yaml:"mode"`
	Port int    `mapstructure:"port" json:"port" yaml:"port"`
}

type Log struct {
	Level      string `mapstructure:"level"       json:"level"       yaml:"level"`
	Dir        string `mapstructure:"dir"         json:"dir"         yaml:"dir"`
	MaxSize    int    `mapstructure:"max_size"    json:"max_size"    yaml:"max_size"`
	MaxBackups int    `mapstructure:"max_backups" json:"max_backups" yaml:"max_backups"`
	MaxAge     int    `mapstructure:"max_age"     json:"max_age"     yaml:"max_age"`
}

// DB 数据库配置；driver 为空时视为未配置
type DB struct {
	Driver   string `mapstructure:"driver"   json:"driver"   yaml:"driver"`
	Host     string `mapstructure:"host"     json:"host"     yaml:"host"`
	Port     int    `mapstructure:"port"     json:"port"     yaml:"port"`
	Username string `mapstructure:"username" json:"username" yaml:"username"`
	Password string `mapstructure:"password" json:"password" yaml:"password"`
	Database string `mapstructure:"database" json:"database" yaml:"database"`
	Path     string `mapstructure:"path"     json:"path"     yaml:"path"` // sqlite
	Charset  string `mapstructure:"charset"  json:"charset"  yaml:"charset"`
	MaxIdle  int    `mapstructure:"max_idle" json:"max_idle" yaml:"max_idle"`
	MaxOpen  int    `mapstructure:"max_open" json:"max_open" yaml:"max_open"`
	LogMode  string `mapstructure:"log_mode" json:"log_mode" yaml:"log_mode"`
}

// Configured 判断 DB 是否已配置
func (d DB) Configured() bool { return d.Driver != "" }

// DSN 根据 driver 拼装连接串（连接目标数据库）
func (d DB) DSN() string {
	switch d.Driver {
	case "mysql":
		return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=%s&parseTime=True&loc=Local",
			d.Username, d.Password, d.Host, d.Port, d.Database, d.Charset)
	case "postgres":
		return fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%d sslmode=disable TimeZone=Asia/Shanghai",
			d.Host, d.Username, d.Password, d.Database, d.Port)
	case "sqlite":
		if d.Path == "" {
			return "go-admin.db"
		}
		return d.Path
	}
	return ""
}

// ServerDSN 返回不带具体 database 的连接串，用于 CREATE DATABASE
// MySQL 连到默认实例；Postgres 连到 "postgres" 系统库。SQLite 无意义返回空串。
func (d DB) ServerDSN() string {
	switch d.Driver {
	case "mysql":
		return fmt.Sprintf("%s:%s@tcp(%s:%d)/?charset=%s&parseTime=True&loc=Local",
			d.Username, d.Password, d.Host, d.Port, d.Charset)
	case "postgres":
		return fmt.Sprintf("host=%s user=%s password=%s dbname=postgres port=%d sslmode=disable TimeZone=Asia/Shanghai",
			d.Host, d.Username, d.Password, d.Port)
	}
	return ""
}

type Redis struct {
	Enable   bool   `mapstructure:"enable"   json:"enable"   yaml:"enable"`
	Addr     string `mapstructure:"addr"     json:"addr"     yaml:"addr"`
	Password string `mapstructure:"password" json:"password" yaml:"password"`
	DB       int    `mapstructure:"db"       json:"db"       yaml:"db"`
}

type Install struct {
	Enable bool `mapstructure:"enable" json:"enable" yaml:"enable"`
}

// Observability 可观测性配置
type Observability struct {
	// Trace 分布式追踪配置
	Trace Trace `mapstructure:"trace" json:"trace" yaml:"trace"`
	// Metrics 指标配置
	Metrics Metrics `mapstructure:"metrics" json:"metrics" yaml:"metrics"`
}

// Trace 分布式追踪配置
type Trace struct {
	// Enable 是否启用追踪
	Enable bool `mapstructure:"enable" json:"enable" yaml:"enable"`
	// Exporter 导出器类型: stdout, otlp
	Exporter string `mapstructure:"exporter" json:"exporter" yaml:"exporter"`
	// Endpoint OTLP 接收端地址，例如 "localhost:4317"(gRPC) 或 "http://localhost:4318"(HTTP)
	// 仅当 Exporter 为 "otlp" 时生效
	Endpoint string `mapstructure:"endpoint" json:"endpoint" yaml:"endpoint"`
	// ServiceName 服务名称
	ServiceName string `mapstructure:"service_name" json:"service_name" yaml:"service_name"`
	// SampleRate 采样率 0.0-1.0
	SampleRate float64 `mapstructure:"sample_rate" json:"sample_rate" yaml:"sample_rate"`
}

// Metrics 指标配置
type Metrics struct {
	// Enable 是否启用指标
	Enable bool `mapstructure:"enable" json:"enable" yaml:"enable"`
	// Exporter 导出器类型: prometheus（预留扩展）
	Exporter string `mapstructure:"exporter" json:"exporter" yaml:"exporter"`
	// Endpoint OTLP metrics 推送地址，例如 "localhost:4317"(gRPC) 或 "http://localhost:4318"(HTTP)
	// 设置后将同时推送指标到 OTLP collector（Prometheus /metrics 端点不受影响）
	Endpoint string `mapstructure:"endpoint" json:"endpoint" yaml:"endpoint"`
	// Path 指标暴露路径
	Path string `mapstructure:"path" json:"path" yaml:"path"`
}

var (
	V       *viper.Viper
	cfgPath string
)

// Load 读取 config.yaml
func Load(path string) (*Config, *viper.Viper, error) {
	cfgPath = path
	V = viper.New()
	V.SetConfigFile(path)
	V.SetConfigType("yaml")
	if err := V.ReadInConfig(); err != nil {
		return nil, nil, fmt.Errorf("read config %s: %w", path, err)
	}
	c := &Config{}
	if err := V.Unmarshal(c); err != nil {
		return nil, nil, fmt.Errorf("unmarshal config: %w", err)
	}
	t := &c.Plugin.PaymentConfig.Topic
	if t.PaymentCallback == "" {
		t.PaymentCallback = "payment.callback"
	}
	if t.RefundCallback == "" {
		t.RefundCallback = "refund.callback"
	}
	if t.PaymentStatus == "" {
		t.PaymentStatus = "payment.status"
	}
	if t.RefundStatus == "" {
		t.RefundStatus = "refund.status"
	}
	if t.UserLimit == "" {
		t.UserLimit = "user.limit"
	}
	if t.PaymentNotifyRetry == "" {
		t.PaymentNotifyRetry = "payment.notify.retry"
	}
	if t.RefundNotifyRetry == "" {
		t.RefundNotifyRetry = "refund.notify.retry"
	}
	return c, V, nil
}

// Path 返回当前配置文件路径
func Path() string { return cfgPath }

// Save 写回 config.yaml（安装向导提交 DB 配置时调用）
func Save(c *Config) error {
	V.Set("app", c.App)
	V.Set("jwt", c.JWT)
	V.Set("log", c.Log)
	V.Set("db", c.DB)
	V.Set("redis", c.Redis)
	V.Set("plugin.payment_config.api_host", c.Plugin.PaymentConfig.ApiHost)
	V.Set("queue.driver", c.Queue.Driver)
	V.Set("rabbitmq.url", c.RabbitMQ.URL)
	V.Set("rabbitmq.explicit", c.RabbitMQ.Explicit)
	V.Set("captcha", c.Captcha)
	V.Set("install", c.Install)
	V.Set("upload", c.Upload)
	V.Set("observability", c.Observability)
	return V.WriteConfig()
}

type Env string

const (
	EnvLocal = "local"
	EnvTest  = "test"
	EnvProd  = "prod"
)

func (e Env) IsLocal() bool {
	return e == EnvLocal
}
func (e Env) IsTest() bool {
	return e == EnvTest
}

func (e Env) IsProd() bool {
	return e == EnvProd
}

func (e Env) String() string {
	return string(e)
}
