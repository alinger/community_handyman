package service

import (
	"testing"

	"github.com/alinger/community-handyman/server/internal/model"
)

func TestMonthlyProgressByDate(t *testing.T) {
	d := func(s string) model.Date {
		v, err := model.ParseDate(s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	start, end := d("2026-12-01"), d("2026-12-30")
	o := &model.Order{ServiceDate: start, MonthlyStart: &start, MonthlyEnd: &end}

	cases := []struct {
		today    string
		used     int
		inPeriod bool
		ended    bool
	}{
		{"2026-11-30", 0, false, false},
		{"2026-12-01", 1, true, false},
		{"2026-12-10", 10, true, false},
		{"2026-12-30", 30, true, false},
		{"2026-12-31", 30, false, true},
	}
	for _, c := range cases {
		p := progress(o, d(c.today))
		if p.Used != c.used || p.InPeriod != c.inPeriod || p.Ended != c.ended || p.Total != 30 {
			t.Errorf("%s: got used=%d in=%v ended=%v total=%d", c.today, p.Used, p.InPeriod, p.Ended, p.Total)
		}
	}
}

func TestMonthlyRefund(t *testing.T) {
	d := func(s string) model.Date {
		v, _ := model.ParseDate(s)
		return v
	}
	start, end := d("2026-12-01"), d("2026-12-30")
	pid := uint64(7)
	mk := func(provider *uint64) *model.Order {
		return &model.Order{ServiceDate: start, MonthlyStart: &start, MonthlyEnd: &end,
			PaidAmount: 3000, ProviderID: provider}
	}

	cases := []struct {
		name      string
		o         *model.Order
		today     string
		amount    int64
		remaining int
	}{
		{"第10天取消退20天", mk(&pid), "2026-12-10", 2000, 20},
		{"首日取消当天算已用", mk(&pid), "2026-12-01", 2900, 29},
		{"服务期未开始全额退", mk(&pid), "2026-11-28", 3000, 30},
		{"无人接单全额退", mk(nil), "2026-12-10", 3000, 30},
		{"最后一天已无剩余", mk(&pid), "2026-12-30", 0, 0},
		{"到期后不可退", mk(&pid), "2026-12-31", 0, 0},
	}
	for _, c := range cases {
		amt, rem, total := monthlyRefund(c.o, d(c.today))
		if amt != c.amount || rem != c.remaining || total != 30 {
			t.Errorf("%s: got amount=%d remaining=%d total=%d", c.name, amt, rem, total)
		}
	}
}
