package service

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/alinger/community-handyman/server/internal/dto"
	"github.com/alinger/community-handyman/server/internal/errs"
	"github.com/alinger/community-handyman/server/internal/model"
	"github.com/alinger/community-handyman/server/internal/repository"
)

// MonthlyDays 包月服务期，从订单的服务日期起算。
// 需求文档 Q-06：不累计、不顺延，过期未用自动作废。
const MonthlyDays = 30

// MonthlyService 包月进度与到期结算。
//
// 包月不再有「每天打卡 / 后台核销」：服务方不需要每做完一家就点一下，
// 后台也不用逐单核销。已用天数完全由日期推算（见 progress），
// 服务期结束后由定时任务 CompleteExpired 自动把订单置为已完成并给服务方入账。
// 服务方没上门由住户投诉，事后再处理，不在前期增加履约方的操作负担。
type MonthlyService struct {
	db     *gorm.DB
	orders *repository.OrderRepo
	income *repository.IncomeRepo
	notify *NotifyService
}

func NewMonthlyService(db *gorm.DB, orders *repository.OrderRepo,
	income *repository.IncomeRepo, notify *NotifyService) *MonthlyService {
	return &MonthlyService{db: db, orders: orders, income: income, notify: notify}
}

// monthlyRange 月卡服务期（含首尾两天）。
// 以订单上的 monthly_start/end 为准；历史数据缺列时按服务日期 + 29 天兜底。
func monthlyRange(o *model.Order) (start, end model.Date) {
	start = o.ServiceDate
	if o.MonthlyStart != nil {
		start = *o.MonthlyStart
	}
	end = model.NewDate(start.Time().AddDate(0, 0, MonthlyDays-1))
	if o.MonthlyEnd != nil {
		end = *o.MonthlyEnd
	}
	return start, end
}

// progress 按日期推算服务进度：服务期开始当天起每过一天算用掉一天（含今天），
// 服务期结束后恒为满额。
func progress(o *model.Order, today model.Date) dto.MonthlyProgress {
	start, end := monthlyRange(o)
	t := today.Time()
	total := int(end.Time().Sub(start.Time()).Hours()/24) + 1
	if total < 1 {
		total = MonthlyDays
	}
	used := 0
	switch {
	case t.After(end.Time()):
		used = total
	case !t.Before(start.Time()):
		used = int(t.Sub(start.Time()).Hours()/24) + 1
	}
	return dto.MonthlyProgress{
		Today:     today.String(),
		StartDate: start.String(),
		EndDate:   end.String(),
		Used:      used,
		Total:     total,
		InPeriod:  !t.Before(start.Time()) && !t.After(end.Time()),
		Ended:     t.After(end.Time()),
	}
}

// MonthlySummary 包月使用情况。
type MonthlySummary struct {
	Total     int    `json:"total"`
	Used      int    `json:"used"`
	Remaining int    `json:"remaining"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Today     string `json:"today"`
	InPeriod  bool   `json:"in_period"`
	Ended     bool   `json:"ended"`
}

// Detail 返回包月使用情况。只允许订单住户本人与服务方本人查看。
func (s *MonthlyService) Detail(ctx context.Context, viewerID uint64, orderNo string) (*MonthlySummary, error) {
	o, err := s.orders.GetByNo(ctx, orderNo)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err)
	}
	if o == nil {
		return nil, errs.Biz(errs.CodeNotFound)
	}
	if o.Plan != model.PlanMonthly {
		return nil, errs.BizMsg(errs.CodeInvalidParam, "该订单不是包月订单")
	}
	isOwner := o.UserID == viewerID
	isProvider := o.ProviderID != nil && *o.ProviderID == viewerID
	if viewerID != 0 && !isOwner && !isProvider {
		return nil, errs.Biz(errs.CodeForbidden)
	}

	p := progress(o, model.NewDate(time.Now()))
	return &MonthlySummary{
		Total:     p.Total,
		Used:      p.Used,
		Remaining: p.Total - p.Used,
		StartDate: p.StartDate,
		EndDate:   p.EndDate,
		Today:     p.Today,
		InPeriod:  p.InPeriod,
		Ended:     p.Ended,
	}, nil
}

// AttachProgressTo 给列表补月卡进度。
// orders 与 list 必须同下标对应（handler 里是同一次循环产出的）。
func (s *MonthlyService) AttachProgressTo(_ context.Context, orders []model.Order, list []dto.OrderResp) {
	today := model.NewDate(time.Now())
	for i := range orders {
		if i >= len(list) || orders[i].Plan != model.PlanMonthly {
			continue
		}
		p := progress(&orders[i], today)
		list[i].Monthly = &p
	}
}

// CompleteExpired 把服务期已结束的包月订单自动置为已完成，并给服务方入账。
// 只处理已有服务方接下的订单；无人接单的包月单不在此结算（需人工退款/处理）。
// 返回本次完成的订单数。可重复调用：状态条件更新 + 入账按订单幂等。
func (s *MonthlyService) CompleteExpired(ctx context.Context, limit int) (int, error) {
	today := model.NewDate(time.Now())
	list, err := s.orders.ListMonthlyInService(ctx, today, limit)
	if err != nil {
		return 0, errs.Wrap(errs.CodeInternal, err)
	}

	done := 0
	for i := range list {
		o := list[i]
		_, end := monthlyRange(&o)
		if !today.Time().After(end.Time()) {
			continue // 兜底数据的服务期可能比 service_date 粗筛更晚
		}
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			ok, uerr := s.orders.WithTx(tx).UpdateStatus(ctx, o.ID, o.Status, model.OrderCompleted,
				map[string]any{"finished_at": time.Now()})
			if uerr != nil {
				return uerr
			}
			if !ok {
				return nil // 已被其他流程改状态，跳过
			}
			if uerr = s.orders.WithTx(tx).AddEvent(ctx, &model.OrderEvent{
				OrderID:  o.ID,
				Node:     string(model.OrderCompleted),
				Operator: "system",
				Remark:   "包月服务期结束，系统自动完成 " + end.String(),
			}); uerr != nil {
				return uerr
			}
			if uerr = s.income.WithTx(tx).Create(ctx, &model.ProviderIncome{
				ProviderID: o.ProviderIDOrDefault(),
				OrderID:    o.ID,
				OrderNo:    o.OrderNo,
				Amount:     o.PaidAmount,
			}); uerr != nil {
				return uerr
			}
			done++
			return nil
		})
		if err != nil {
			slog.Error("包月到期自动完成失败", "order_no", o.OrderNo, "err", err)
			continue
		}
		if s.notify != nil {
			s.notify.OrderEvent(ctx, o.UserID, o.OrderNo, "包月服务已结束", "包月服务期已结束，感谢使用")
		}
	}
	return done, nil
}

// monthlyRefund 包月取消时的应退金额（分）与剩余/总天数。
//
// 按剩余天数比例退：实付 × 剩余天数 ÷ 总天数，向下取整到分。
// 取消当天算已使用——当天可能已经上过门，所以第 10 天取消退 20/30，而不是 21/30。
// 服务期还没开始，或还没有服务方接单（没人服务过），全额退。
func monthlyRefund(o *model.Order, today model.Date) (amount int64, remaining, total int) {
	p := progress(o, today)
	refundable := o.Refundable()
	if o.ProviderID == nil || p.Used == 0 {
		return refundable, p.Total, p.Total
	}
	remaining = p.Total - p.Used
	if remaining <= 0 {
		return 0, 0, p.Total
	}
	amount = o.PaidAmount * int64(remaining) / int64(p.Total)
	if amount > refundable {
		amount = refundable
	}
	return amount, remaining, p.Total
}
