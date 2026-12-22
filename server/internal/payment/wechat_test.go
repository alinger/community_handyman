package payment

import "testing"

func TestNormalizeRefundStatus(t *testing.T) {
	cases := map[string]string{
		"SUCCESS":    RefundStatusSuccess,
		"PROCESSING": RefundStatusProcessing,
		"CLOSED":     RefundStatusFailed,
		"ABNORMAL":   RefundStatusFailed,
		"":           RefundStatusFailed, // 无法识别一律按失败处理，不能把没退成的钱记成已退
		"UNKNOWN":    RefundStatusFailed,
	}
	for in, want := range cases {
		if got := normalizeRefundStatus(in); got != want {
			t.Errorf("normalizeRefundStatus(%q) = %q, want %q", in, got, want)
		}
	}
}
