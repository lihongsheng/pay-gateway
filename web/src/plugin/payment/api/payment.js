import request from '@/utils/request'

// application
export const appList     = (params) => request.get('/private/v1/plugin/payment/application/search', { params })
export const appDetail   = (params) => request.get('/private/v1/plugin/payment/application', { params })
export const appCreate   = (data)   => request.post('/private/v1/plugin/payment/application', data)
export const appUpdate   = (data)   => request.post('/private/v1/plugin/payment/application', data)
export const appStatus   = (data)   => request.post('/private/v1/plugin/payment/application/status', data)
export const appQrcode   = (params) => request.get('/private/v1/plugin/payment/application/qrcode', { params })

// payment account
export const accountDetail  = (params) => request.get('/private/v1/plugin/payment/payment_account', { params })
export const accountSave   = (data)   => request.post('/private/v1/plugin/payment/payment_account', data)
export const accountList   = (params) => request.get('/private/v1/plugin/payment/payment_account/list', { params })
export const channelPayment = (params) => request.get('/private/v1/plugin/payment/payment_account/channel/payment', { params })
export const channelConfig  = (params) => request.get('/private/v1/plugin/payment/payment_account/channel/config', { params })
export const testQrcode    = (params) => request.get('/private/v1/plugin/payment/payment_account/test/qrcode', { params })

// trade
export const tradeDetail  = (params) => request.get('/private/v1/plugin/payment/trade', { params })
export const tradeList    = (params) => request.get('/private/v1/plugin/payment/trade/search', { params })
export const tradeRefund  = (data)   => request.post('/private/v1/plugin/payment/refund', data)
export const refundDetail = (params) => request.get('/private/v1/plugin/payment/refund', { params })
export const refundList   = (params) => request.get('/private/v1/plugin/payment/refund/search', { params })
export const refundAmount = (params) => request.get('/private/v1/plugin/payment/refund/amount', { params })

// dashboard
export const dashboardTotalRequest     = (params) => request.get('/private/v1/plugin/payment/dashboard/total_request', { params })
export const dashboardIndex            = (params) => request.get('/private/v1/plugin/payment/dashboard/index', { params })
export const dashboardMchIndex         = (params) => request.get('/private/v1/plugin/payment/dashboard/mch-index', { params })
export const dashboardMchAppIndex      = (params) => request.get('/private/v1/plugin/payment/dashboard/mch-app-index', { params })
export const dashboardMchAppAccountAll = (params) => request.get('/private/v1/plugin/payment/dashboard/mch-app-account-all-index', { params })
export const dashboardSearch           = (params) => request.get('/private/v1/plugin/payment/dashboard/search', { params })
