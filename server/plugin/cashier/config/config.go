package config

type Theme struct {
	MerchantNo string `mapstructure:"merchant_no" yaml:"merchant_no" json:"merchant_no"`
	AppNo      string `mapstructure:"app_no" yaml:"app_no" json:"app_no"`
	Brand      string `mapstructure:"brand" yaml:"brand" json:"brand"`
	Palette    string `mapstructure:"palette" yaml:"palette" json:"palette"`
}
type Config struct {
	Themes []Theme `mapstructure:"themes" yaml:"themes" json:"themes"`
}
