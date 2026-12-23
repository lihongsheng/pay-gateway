package api

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/enum"
	service "github.com/lihongsheng/pay-gateway/plugin/routing/application"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	serviceSys "github.com/lihongsheng/pay-gateway/service/system"
	"github.com/lihongsheng/pay-gateway/utils/jwt"
	"github.com/lihongsheng/pay-gateway/utils/response"
	"go.uber.org/zap"
)

// ─── 全局服务引用，由 plugin.go InitServices 初始化 ─────────────────────────

var (
	ruleService   service.RoutingRuleService
	schemaService *domain.RuleSchemaService
)

// merchantScope 只有平台身份可以不指定商户。
func merchantScope(c *gin.Context) (string, bool) {
	ctx := c.Request.Context()
	user, err := jwt.GetUser(ctx)
	if err == nil {
		if user.SystemType == enum.SystemTypePlatform {
			return "", true
		}
		if user.SystemType == enum.SystemTypeMch && user.MchID > 0 {
			mch, e := serviceSys.DefaultMch.Get(ctx, user.MchID)
			if e == nil && mch != nil && mch.MchNo != "" {
				return mch.MchNo, true
			}
		}
	}
	response.Fail(c, "无权访问")
	return "", false
}

// InitAPI 初始化 API 层依赖
func InitAPI(svc service.RoutingRuleService, schema *domain.RuleSchemaService) {
	ruleService = svc
	schemaService = schema
}

// ─── API 处理函数 ─────────────────────────────────────────────────────────

// GetRoutingSchema
// @Summary   获取路由规则 Schema
// @Tags      RoutingRule
// @Security  BearerAuth
// @Produce   json
// @Success   200  {object}  response.Body{data=dto.RuleSchema}
// @Router    /private/v1/plugin/routing/schema [get]
func GetRoutingSchema(c *gin.Context) {
	result := schemaService.GetSchema()
	response.OK(c, result)
}

// PageRoutingRules
// @Summary   分页查询路由规则
// @Tags      RoutingRule
// @Security  BearerAuth
// @Produce   json
// @Param     data  query  dto.RoutingRuleQueryRequest  true  "查询参数"
// @Success   200  {object}  response.Body{data=dto.RoutingRulePageResult}
// @Router    /private/v1/plugin/routing/rule/search [get]
func PageRoutingRules(c *gin.Context) {
	var req dto.RoutingRuleQueryRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}

	// 商户用户只能查询自己的规则
	mchNo, ok := merchantScope(c)
	if !ok {
		return
	}
	if mchNo != "" {
		req.MchNo = mchNo
	}

	result, err := ruleService.Page(c.Request.Context(), &req)
	if err != nil {
		zap.L().Error("查询路由规则失败", zap.Error(err))
		response.Fail(c, "查询失败")
		return
	}

	response.OK(c, result)
}

// GetRoutingRule
// @Summary   获取路由规则详情
// @Tags      RoutingRule
// @Security  BearerAuth
// @Produce   json
// @Param     id  query  int  true  "规则ID"
// @Success   200  {object}  response.Body{data=dto.RoutingRuleResponse}
// @Router    /private/v1/plugin/routing/rule [get]
func GetRoutingRule(c *gin.Context) {
	idStr := c.Query("id")
	if idStr == "" {
		response.Fail(c, "参数错误：id不能为空")
		return
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		response.Fail(c, "参数错误：id无效")
		return
	}

	scope, ok := merchantScope(c)
	if !ok {
		return
	}
	result, err := ruleService.GetByID(c.Request.Context(), id, scope)
	if err != nil {
		zap.L().Error("获取路由规则详情失败", zap.Error(err))
		response.Fail(c, "查询失败")
		return
	}

	response.OK(c, result)
}

// SaveRoutingRule
// @Summary   新增/更新路由规则（有id为更新，无id为新增）
// @Tags      RoutingRule
// @Security  BearerAuth
// @Accept    json
// @Produce   json
// @Param     data  body  dto.RoutingRuleCreateRequest  true  "规则数据"
// @Success   200  {object}  response.Body{msg=string}
// @Router    /private/v1/plugin/routing/rule [post]
func SaveRoutingRule(c *gin.Context) {
	var req dto.RoutingRuleCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}

	// 商户用户自动填充 mchNo，不允许修改
	mchNo, ok := merchantScope(c)
	if !ok {
		return
	}
	if mchNo != "" {
		req.MchNo = mchNo
		// Only platform operators can change the engine of an existing policy.
		expected := "builtin"
		if req.ID > 0 {
			current, err := ruleService.GetByID(c.Request.Context(), req.ID, mchNo)
			if err != nil {
				response.Fail(c, "规则不可用")
				return
			}
			expected = current.Engine
		}
		if req.Engine != "" && req.Engine != expected {
			response.Fail(c, "仅平台可切换引擎")
			return
		}
		req.Engine = expected
	}
	var msg string
	var err error
	if req.ID > 0 {
		msg, err = ruleService.Update(c.Request.Context(), &req)
	} else {
		msg, err = ruleService.Create(c.Request.Context(), &req)
	}

	if err != nil {
		zap.L().Error("保存路由规则失败", zap.Error(err))
		response.Fail(c, err.Error())
		return
	}

	response.OKMsg(c, msg)
}

// ToggleRoutingRuleStatus
// @Summary   切换路由规则状态
// @Tags      RoutingRule
// @Security  BearerAuth
// @Accept    json
// @Produce   json
// @Param     data  body  dto.RoutingRuleStatusRequest  true  "状态切换请求"
// @Success   200  {object}  response.Body{msg=string}
// @Router    /private/v1/plugin/routing/rule/status [post]
func ToggleRoutingRuleStatus(c *gin.Context) {
	var req dto.RoutingRuleStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}

	scope, ok := merchantScope(c)
	if !ok {
		return
	}
	if err := ruleService.ToggleStatus(c.Request.Context(), &req, scope); err != nil {
		zap.L().Error("切换路由规则状态失败", zap.Error(err))
		response.Fail(c, err.Error())
		return
	}

	response.OKMsg(c, "状态更新成功")
}

// ListAvailableSingleAccounts
// @Summary   获取可用单商户收单账号
// @Tags      RoutingRule
// @Security  BearerAuth
// @Produce   json
// @Param     mchNo query string false "商户编号"
// @Param     appNo query string false "应用编号"
// @Param     ruleId  query  int  false  "规则ID（排除已绑定的账号）"
// @Success   200  {object}  response.Body{data=[]dto.AvailableAccount}
// @Router    /private/v1/plugin/routing/rule/available-accounts [get]
func ListAvailableSingleAccounts(c *gin.Context) {
	var ruleID int64
	if ruleIdStr := c.Query("ruleId"); ruleIdStr != "" {
		var err error
		ruleID, err = strconv.ParseInt(ruleIdStr, 10, 64)
		if err != nil || ruleID < 0 {
			response.Fail(c, "规则ID无效")
			return
		}
	}
	merchant, ok := merchantScope(c)
	if !ok {
		return
	}
	if merchant == "" {
		merchant = c.Query("mchNo")
	}
	result, err := ruleService.ListAvailableSingleAccounts(c.Request.Context(), ruleID, merchant, c.Query("appNo"))
	if err != nil {
		zap.L().Error("获取可用收单账号失败", zap.Error(err))
		response.Fail(c, "查询失败")
		return
	}

	response.OK(c, result)
}
