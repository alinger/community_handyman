package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/alinger/community-handyman/server/internal/errs"
)

// phoneOpenIDPrefix 手机号注册账号的占位 openid 前缀，只为占住唯一约束，不能用于微信支付。
const phoneOpenIDPrefix = "phone_"

type openIDResolver func(ctx context.Context, code string) (string, error)

// payerOpenID 决定 JSAPI 支付的付款人。
//
// 优先用本次 wx.login 的 code：付款人必须是当前打开小程序的微信用户，
// 手机号账号没有真实 openid，账号也可能换了一个微信登录。
// 换到的 openid 只用于这次支付，不写回账号，避免和已有微信账号撞唯一约束。
// 没有 code 或换取失败时退回账号上的真实 openid。
func payerOpenID(ctx context.Context, stored, code string, resolve openIDResolver) (string, error) {
	if strings.HasPrefix(stored, phoneOpenIDPrefix) {
		stored = ""
	}
	code = strings.TrimSpace(code)
	if code == "" || resolve == nil {
		return stored, nil
	}
	openid, err := resolve(ctx, code)
	if err == nil {
		return openid, nil
	}
	slog.WarnContext(ctx, "支付时换取 openid 失败", "err", err)
	if stored != "" {
		return stored, nil
	}
	// 不透传登录类错误码：401 会让客户端把用户登出
	return "", errs.BizMsg(errs.CodePayFailed, "获取微信支付身份失败，请重试")
}
