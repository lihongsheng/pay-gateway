package application

import (
	"context"
	"fmt"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	errors2 "github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"

	"github.com/lihongsheng/payment-sdk/driver/iface"
	"github.com/lihongsheng/payment-sdk/enum/channel"
)

// PaymentAccountService 管理收单账号、渠道参数和产品配置。
type PaymentAccountService interface {
	// Get 按主键读取账号及其支付方式配置。
	Get(ctx context.Context, id int64) (*dto.PaymentAccountDetail, error)
	// GetByAccountNo 按账号编号查询并核对所属应用和商户。
	GetByAccountNo(ctx context.Context, accNo string) (*entity.PaymentAccount, error)
	// Save 校验渠道配置并在同一事务中保存账号、推进应用账号版本。
	Save(ctx context.Context, app *dto.PaymentAccountCreateRequest) error
	// GetAccountByAppNo 查询应用下的收单账号及各自的支付产品配置。
	GetAccountByAppNo(ctx context.Context, appNo string) ([]*dto.PaymentAccountDetail, error)
	// GetApplicationChannelConfig 返回 SDK 注册的渠道配置选项，当前不按 appNo 筛选。
	GetApplicationChannelConfig(ctx context.Context, appNo string) ([]*iface.ChannelOption, error)
	// GetPaymentProduct 按渠道编码列出支持的支付方式及其产品。
	GetPaymentProduct(channelCode string) ([]dto.PaymentMethodConfig, error)
}

type paymentAccountService struct {
	appRepo            repo.ApplicationRepo
	mchRepo            repo.MerchantReader
	paymentAccountRepo repo.PaymentAccountRepo
	unit               repo.UnitOfWork
	channels           repo.Channels
}

func NewPaymentAccountService(appRepo repo.ApplicationRepo, mchRepo repo.MerchantReader, paymentAccountRepo repo.PaymentAccountRepo, unit repo.UnitOfWork, channels repo.Channels) PaymentAccountService {
	return &paymentAccountService{
		appRepo:            appRepo,
		mchRepo:            mchRepo,
		paymentAccountRepo: paymentAccountRepo,
		unit:               unit, channels: channels,
	}
}

func (s *paymentAccountService) GetApplicationAccount(ctx context.Context, appNo string, user *dto.User) ([]*model.PaymentAccount, error) {
	application, err := s.appRepo.GetByAppNoFormCache(ctx, appNo)
	if err != nil {
		return nil, err
	}
	mch, err := s.mchRepo.GetByMchNo(ctx, application.MchNo)
	if err != nil {
		return nil, err
	}
	err = user.ISHaveMchID(mch.MchNo)
	if err != nil {
		return nil, err
	}
	apps, err := s.paymentAccountRepo.GetOnlyAppNO(ctx, []string{appNo})
	if err != nil {
		return nil, err
	}
	return apps, nil
}

func (s *paymentAccountService) Save(ctx context.Context, app *dto.PaymentAccountCreateRequest) error {
	if err := app.Validate(); err != nil {
		return err
	}
	id := channel.Channel(channel.Channel_value[app.Channel])
	// 先用对应渠道的配置规范校验参数，避免无效配置写入后才在支付时失败。
	if err := s.channels.ValidateConfig(id, app.ChannelConfig); err != nil {
		return errors2.NewError(errors2.ErrCodeInvalidParam, err.Error())
	}
	application, err := s.appRepo.GetByAppNo(ctx, app.AppNo)
	if err != nil {
		return err
	}
	if app.MchNo != "" && app.MchNo != application.MchNo {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "无效商户")
	}
	if app.MchNo == "" {
		app.MchNo = application.MchNo
	}
	_, err = s.mchRepo.GetByMchNo(ctx, application.MchNo)
	if err != nil {
		return err
	}
	version := entity.GenAppAccountVersion()
	// 账号配置与应用账号版本一起提交，使各实例能依据版本变化重新加载账号列表。
	err = s.unit.Within(ctx, func(ctx context.Context) error {
		if err := s.paymentAccountRepo.Save(ctx, app); err != nil {
			return err
		}
		return s.appRepo.UpdateApplicationAccountVersion(ctx, app.AppNo, version)
	})
	if err != nil {
		return err
	}
	// 本地刷新发生在事务提交之后，此处报错时数据库中的配置已经保存。
	err = s.paymentAccountRepo.RefreshAppAccountsCache(ctx, app.AppNo, version)
	if err != nil {
		return err
	}
	return nil
}

func (s *paymentAccountService) GetByAccountNo(ctx context.Context, accNo string) (*entity.PaymentAccount, error) {
	account, err := s.paymentAccountRepo.GetByAccountNoFormCache(ctx, accNo)
	if err != nil {
		return nil, err
	}
	application, err := s.appRepo.GetByAppNoFormCache(ctx, account.AppNo)
	if err != nil {
		return nil, err
	}
	if account.MchNo != application.MchNo {
		return nil, repo.ErrNotFound
	}
	_, err = s.mchRepo.GetByMchNo(ctx, application.MchNo)
	if err != nil {
		return nil, err
	}

	return account, nil
}

func (s *paymentAccountService) GetAccountByAppNo(ctx context.Context, appNo string) ([]*dto.PaymentAccountDetail, error) {
	application, err := s.appRepo.GetByAppNoFormCache(ctx, appNo)
	if err != nil {
		return nil, err
	}
	_, err = s.mchRepo.GetByMchNo(ctx, application.MchNo)
	if err != nil {
		return nil, err
	}
	apps, err := s.paymentAccountRepo.GetByAppNo(ctx, appNo, nil)
	if err != nil {
		return nil, err
	}
	var result = make([]*dto.PaymentAccountDetail, 0, len(apps))
	for _, app := range apps {
		tmp, err := s.entityToParamResponse(app)
		if err != nil {
			return nil, err
		}
		result = append(result, tmp)
	}
	return result, nil
}

func (s *paymentAccountService) Get(ctx context.Context, id int64) (*dto.PaymentAccountDetail, error) {
	app, err := s.paymentAccountRepo.GetFormCache(ctx, id)
	if err != nil {
		return nil, err
	}
	_, err = s.mchRepo.GetByMchNo(ctx, app.MchNo)
	if err != nil {
		return nil, err
	}
	return s.entityToParamResponse(app)
}

func (s *paymentAccountService) entityToParamResponse(app *entity.PaymentAccount) (*dto.PaymentAccountDetail, error) {
	payDri, err := s.channels.GetPaymentDriver(channel.Channel(channel.Channel_value[app.Channel]))
	if err != nil {
		return nil, err
	}
	products := payDri.GetSupportProduct()
	options := payDri.GetConfigOptions()
	result := &dto.PaymentAccountDetail{
		AppNo:               app.AppNo,
		Channel:             app.Channel,
		ChannelName:         options.Label,
		ChannelConfig:       app.ChannelConfig,
		Extend:              app.Extend,
		ID:                  app.ID,
		MchNo:               app.MchNo,
		AccountNo:           app.AccountNo,
		Name:                app.Name,
		PaymentMethodConfig: BuildPaymentMethod(products, app.PaymentMethod),
		Remark:              app.Remark,
		Status:              int(app.Status),
		ChannelOption:       options,
		CreatedAt:           app.CreatedAt,
		ValidateStatus:      app.ValidateStatus,
		MaxLimit:            app.MaxLimit,
	}
	return result, nil
}

// BuildPaymentMethod 以渠道支持的方式和产品为准，再标出当前账号已经配置的组合。
func BuildPaymentMethod(payDri []iface.PaymentMethod, have []entity.PaymentMethod) []dto.PaymentMethodConfig {
	var result = make([]dto.PaymentMethodConfig, 0, len(have))
	var maps = map[string][]entity.PaymentMethod{}
	for _, item := range have {
		if item2, exists := maps[item.Method]; exists {
			fmt.Println(item2)
			maps[item.Method] = append(maps[item.Method], item)
		} else {
			maps[item.Method] = []entity.PaymentMethod{item}
		}
	}
	for _, item := range payDri {
		r := dto.PaymentMethodConfig{
			Method:  item.Method,
			Label:   item.Label,
			Product: []dto.PaymentProductConfig{},
		}
		for _, item2 := range item.Product {
			tmp := dto.PaymentProductConfig{
				Product: item2.Product,
				Label:   item2.Label,
			}
			if products, exists := maps[item.Method]; exists {
				for _, item3 := range products {
					if item3.Product == item2.Product {
						tmp.Used = true
						break
					}
				}
			}
			r.Product = append(r.Product, tmp)
		}
		result = append(result, r)
	}
	return result
}

func (s *paymentAccountService) GetApplicationChannelConfig(ctx context.Context, appNo string) ([]*iface.ChannelOption, error) {
	return s.channels.ChannelOptions(), nil
}

func (s *paymentAccountService) GetPaymentProduct(channelCode string) ([]dto.PaymentMethodConfig, error) {
	payDri, err := s.channels.GetPaymentDriver(channel.Channel(channel.Channel_value[channelCode]))
	if err != nil {
		return nil, err
	}
	products := payDri.GetSupportProduct()
	var result = make([]dto.PaymentMethodConfig, len(products))
	for i, v := range products {
		result[i] = dto.PaymentMethodConfig{
			Method:  v.Method,
			Label:   v.Label,
			Product: make([]dto.PaymentProductConfig, 0, len(v.Product)),
		}
		for _, v2 := range v.Product {
			result[i].Product = append(result[i].Product, dto.PaymentProductConfig{
				Product: v2.Product,
				Label:   v2.Label,
			})
		}
	}
	return result, nil
}
