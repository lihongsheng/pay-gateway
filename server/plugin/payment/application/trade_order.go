package application

import (
	"context"
	"errors"
	system2 "github.com/lihongsheng/pay-gateway/model/system"

	"time"

	dtoSys "github.com/lihongsheng/pay-gateway/dto/system"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"
)

// TradeOrderService 提供后台支付单检索与详情查询。
type TradeOrderService interface {
	// Search 按时间和商户筛选支付单，返回补齐关联名称的当前页。
	Search(ctx context.Context, req *dto.TradeSearchRequest) ([]*dto.TradeSearchResponse, error)
	// Count 统计符合条件的支付单总数，不受分页游标影响。
	Count(ctx context.Context, req *dto.TradeSearchRequest) (int64, error)
	// Detail 按商户、应用和商户订单号查询交易详情。
	Detail(ctx context.Context, mchNO string, appNO string, orderNo string) (*dto.TradeOrderDetail, error)
	// Log 预留按商户和订单查询请求日志的入口，当前返回未实现错误。
	Log(ctx context.Context, machID int64, orderNo string, user *dto.User) ([]*model.PaymentRequestLog, error)
}

type tradeOrderService struct {
	paymentOrderRepo   repo.PaymentOrderRepo
	mchRepo            repo.MerchantReader
	appRepo            repo.ApplicationRepo
	paymentAccountRepo repo.PaymentAccountRepo
}

func NewTradeOrderService(
	paymentOrderRepo repo.PaymentOrderRepo,
	mchRepo repo.MerchantReader,
	appRepo repo.ApplicationRepo,
	paymentAccountRepo repo.PaymentAccountRepo,
) TradeOrderService {
	return &tradeOrderService{
		paymentOrderRepo:   paymentOrderRepo,
		mchRepo:            mchRepo,
		appRepo:            appRepo,
		paymentAccountRepo: paymentAccountRepo,
	}
}

func (t *tradeOrderService) Search(ctx context.Context, req *dto.TradeSearchRequest) ([]*dto.TradeSearchResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	models, err := t.paymentOrderRepo.SearchModel(ctx, &dto.SearchRequest{
		UseCursor: req.UseCursor, BeforeID: req.BeforeID, BeforeTime: req.BeforeTime,
		OrderNo:   req.OrderNo,
		TradeNo:   req.TradeNo,
		AppNo:     req.AppNo,
		MchNo:     req.MchNo,
		StartTime: req.StartTime,
		EndTime:   req.EndTime,
		Status:    req.Status,
		Page:      req.Page,
		PageSize:  req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return nil, nil
	}
	return t.EntityToParamResponse(ctx, models)
}

func (t *tradeOrderService) EntityToParamResponse(ctx context.Context, req []*model.PaymentOrder) ([]*dto.TradeSearchResponse, error) {
	mch, app, paymentAccount, err := t.getLink(ctx, req)
	if err != nil {
		return nil, err
	}
	var res []*dto.TradeSearchResponse
	for _, v := range req {
		accountName := ""
		if paymentAccount[v.PaymentAccountNo] != nil {
			accountName = paymentAccount[v.PaymentAccountNo].Name
		}
		tmp := &dto.TradeSearchResponse{ID: v.ID,
			MchNo:          v.MchNo,
			MchName:        mch[v.MchNo].MchName,
			AppNo:          v.AppNo,
			AppName:        app[v.AppNo].AppName,
			TradeNo:        v.TradeNo,
			OrderNo:        v.OrderNo,
			AccountNo:      v.PaymentAccountNo,
			AccountName:    accountName,
			PaymentMethod:  v.PaymentMethod,
			PaymentProduct: v.PaymentProduct,
			Amount:         v.PaymentAmount,
			Status:         payment.Status(v.Status),
			CreatedAt:      v.CreatedAt,
			OrderTime:      time.Unix(v.OrderCreate, 0),
			Subject:        v.OrderSubject,
		}
		res = append(res, tmp)
	}
	return res, nil
}

// getLink 按本页订单去重并批量加载关联信息，列表和详情复用同一组编号映射。
func (t *tradeOrderService) getLink(ctx context.Context, req []*model.PaymentOrder) (mch map[string]*system2.Merchant, app map[string]*model.Application, paymentAccount map[string]*model.PaymentAccount, err error) {
	var mchNos = []string{}
	var existMchNos = map[string]string{}
	var appNos = []string{}
	var existAppNos = map[string]string{}
	var paymentAccountNos = []string{}
	var existPaymentAccountNos = map[string]string{}
	for _, v := range req {
		if _, ok := existMchNos[v.MchNo]; !ok {
			mchNos = append(mchNos, v.MchNo)
			existMchNos[v.MchNo] = v.MchNo
		}
		if _, ok := existAppNos[v.AppNo]; !ok {
			appNos = append(appNos, v.AppNo)
			existAppNos[v.AppNo] = v.AppNo
		}
		if _, ok := existPaymentAccountNos[v.PaymentAccountNo]; !ok {
			paymentAccountNos = append(paymentAccountNos, v.PaymentAccountNo)
			existPaymentAccountNos[v.PaymentAccountNo] = v.PaymentAccountNo
		}
	}
	mchs, err := t.mchRepo.Search(ctx, dtoSys.MchQueryRequest{MchNos: mchNos, Page: 1, PageSize: len(mchNos)})
	if err != nil {
		return nil, nil, nil, err
	}
	mch = map[string]*system2.Merchant{}
	if len(mchs) == 0 {
		return nil, nil, nil, errors.New("商户不存在")
	}
	for _, v := range mchs {
		mch[v.MchNo] = v
	}
	apps, err := t.appRepo.Search(ctx, &dto.ApplicationQueryRequest{AppNos: appNos, Page: 1, PageSize: len(appNos)})
	if err != nil {
		return nil, nil, nil, err
	}
	app = map[string]*model.Application{}
	if len(apps) == 0 {
		return nil, nil, nil, errors.New("应用不存在")
	}
	for _, v := range apps {
		app[v.AppNo] = v
	}
	paymentAccounts, err := t.paymentAccountRepo.GetOnlyAccountNo(ctx, paymentAccountNos)
	paymentAccount = map[string]*model.PaymentAccount{}
	if err != nil {
		return nil, nil, nil, err
	}
	for _, v := range paymentAccounts {
		paymentAccount[v.AccountNo] = v
	}
	return mch, app, paymentAccount, nil
}

func (t *tradeOrderService) Count(ctx context.Context, req *dto.TradeSearchRequest) (int64, error) {
	if err := req.Validate(); err != nil {
		return 0, err
	}
	// 总数按完整筛选范围计算，游标只决定本页从哪一条开始读取。
	c, err := t.paymentOrderRepo.Count(ctx, &dto.SearchRequest{
		OrderNo:   req.OrderNo,
		TradeNo:   req.TradeNo,
		AppNo:     req.AppNo,
		MchNo:     req.MchNo,
		StartTime: req.StartTime,
		EndTime:   req.EndTime,
		Status:    req.Status,
		Page:      req.Page,
		PageSize:  req.PageSize,
	})
	if err != nil {
		return 0, err
	}
	return c, nil
}

func (t *tradeOrderService) Detail(ctx context.Context, mchNO string, appNO string, orderNo string) (*dto.TradeOrderDetail, error) {
	if mchNO == "" || orderNo == "" || appNO == "" {
		return nil, errors.New("参数错误")
	}
	m, err := t.paymentOrderRepo.GetModel(ctx, public.QueryPaymentRequest{
		OrderNo: orderNo,
		MchNo:   mchNO,
		AppNo:   appNO,
	}, nil)
	if err != nil {
		return nil, err
	}
	detail, err := t.EntityToParamResponseDetail(ctx, []*model.PaymentOrder{m})
	if err != nil {
		return nil, err
	}
	return detail[0], nil
}

func (t *tradeOrderService) EntityToParamResponseDetail(ctx context.Context, req []*model.PaymentOrder) ([]*dto.TradeOrderDetail, error) {
	mch, app, paymentAccount, err := t.getLink(ctx, req)
	if err != nil {
		return nil, err
	}
	var res []*dto.TradeOrderDetail
	for _, v := range req {
		accountName := ""
		if account := paymentAccount[v.PaymentAccountNo]; account != nil {
			accountName = account.Name
		}
		tmp := &dto.TradeOrderDetail{
			MchNo:          v.MchNo,
			MchName:        mch[v.MchNo].MchName,
			AppNo:          v.AppNo,
			AppName:        app[v.AppNo].AppName,
			TradeNo:        v.TradeNo,
			OrderNo:        v.OrderNo,
			AccountNo:      v.PaymentAccountNo,
			AccountName:    accountName,
			PaymentMethod:  v.PaymentMethod,
			PaymentProduct: v.PaymentProduct,
			OutMchTradeNo:  v.OutMchTradeNo,
			Amount:         v.PaymentAmount,
			Status:         payment.Status(v.Status),
			CreatedAt:      v.CreatedAt,
			OrderTime:      time.Unix(v.OrderCreate, 0),
			RedirectURL:    v.RedirectURL,
			NotifyUrl:      v.NotifyURL,
			ExtParams:      v.ExtParam,
			ThirdMsg:       v.ThirdMsg,
			ThirdCode:      v.ThirdCode,
			Subject:        v.OrderSubject,
			Desc:           v.OrderDesc,
			NotifyStatus:   int(v.NotifyStatus),
		}
		res = append(res, tmp)
	}
	return res, nil
}

func (t *tradeOrderService) Log(ctx context.Context, machID int64, orderNo string, user *dto.User) ([]*model.PaymentRequestLog, error) {
	// 未实现
	return nil, errors.New("未实现")
}
