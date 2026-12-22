// Package payment 封装支付渠道。
// 业务层只依赖 Gateway 接口：商户号下来后新增微信实现即可，service 代码不用改。
package payment

import (
	"context"
	"net/http"
)

// PrepayRequest 统一下单入参。
type PrepayRequest struct {
	OrderNo     string
	Amount      int64 // 单位分
	Description string
	OpenID      string // 小程序支付必需
}

// PrepayResult 统一下单结果。Params 直接交给小程序 wx.requestPayment。
type PrepayResult struct {
	Provider string            `json:"provider"`
	PrepayID string            `json:"prepay_id"`
	Params   map[string]string `json:"params,omitempty"`
	Mock     bool              `json:"mock"`
	MockHint string            `json:"mock_hint,omitempty"`
}

// Notify 是归一化后的支付回调。
type Notify struct {
	OrderNo       string
	TransactionID string
	OutTradeNo    string
	Amount        int64
	Success       bool
	Raw           []byte
}

// RefundRequest 退款入参。Total 是原订单金额，微信要求同时传。
type RefundRequest struct {
	OrderNo     string
	OutRefundNo string
	Amount      int64
	Total       int64
	Reason      string
}

// 退款渠道状态（归一化）。
const (
	RefundStatusSuccess    = "success"    // 已到账
	RefundStatusProcessing = "processing" // 渠道已受理，最终结果以回调为准
	RefundStatusFailed     = "failed"     // 退款关闭或异常
)

// RefundResult 退款结果。
type RefundResult struct {
	RefundID    string
	OutRefundNo string
	// Success 为真表示渠道已受理（成功或处理中），失败（关闭/异常）为假。
	Success bool
	// Status 归一化状态：success / processing / failed。
	Status string
}

// RefundNotify 是归一化后的退款回调。
type RefundNotify struct {
	OutRefundNo string
	RefundID    string
	OutTradeNo  string
	Amount      int64
	// Status 归一化状态：success / failed（回调只会给终态）。
	Status string
	Raw    []byte
}

// Gateway 是支付渠道抽象。
type Gateway interface {
	// Name 返回渠道标识，用于日志与回调路由。
	Name() string
	// Prepay 统一下单。
	Prepay(ctx context.Context, req PrepayRequest) (PrepayResult, error)
	// VerifyNotify 验签并解析回调。验签失败必须返回错误。
	VerifyNotify(ctx context.Context, header http.Header, body []byte) (*Notify, error)
	// Refund 发起退款。
	Refund(ctx context.Context, req RefundRequest) (RefundResult, error)
	// VerifyRefundNotify 验签并解析退款回调。验签失败必须返回错误。
	VerifyRefundNotify(ctx context.Context, header http.Header, body []byte) (*RefundNotify, error)
}
