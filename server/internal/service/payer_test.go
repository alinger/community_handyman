package service

import (
	"context"
	"errors"
	"testing"

	"github.com/alinger/community-handyman/server/internal/errs"
)

func TestPayerOpenID(t *testing.T) {
	ok := func(context.Context, string) (string, error) { return "wx_current", nil }
	fail := func(context.Context, string) (string, error) {
		return "", errs.BizMsg(errs.CodeUnauthorized, "失效")
	}
	cases := []struct {
		name, stored, code, want string
		resolve                  openIDResolver
		wantErr                  bool
	}{
		{name: "手机号账号带 code", stored: "phone_13800000000", code: "c", resolve: ok, want: "wx_current"},
		{name: "手机号账号不带 code 不能把占位值传给微信", stored: "phone_13800000000", resolve: ok, want: ""},
		{name: "手机号账号换取失败", stored: "phone_13800000000", code: "c", resolve: fail, wantErr: true},
		{name: "微信账号以当前微信用户为准", stored: "wx_old", code: "c", resolve: ok, want: "wx_current"},
		{name: "旧版客户端不带 code", stored: "wx_old", resolve: ok, want: "wx_old"},
		{name: "换取失败退回账号 openid", stored: "wx_old", code: "c", resolve: fail, want: "wx_old"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := payerOpenID(context.Background(), c.stored, c.code, c.resolve)
			if c.wantErr {
				var be *errs.BizError
				if err != nil && (!errors.As(err, &be) || be.Code != errs.CodePayFailed) {
					t.Fatalf("错误码应为支付失败，实际 %d", be.Code)
				}
				if err == nil {
					t.Fatal("应当报错")
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("got %q err %v，期望 %q", got, err, c.want)
			}
		})
	}
}
