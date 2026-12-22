package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/alinger/community-handyman/server/internal/model"
)

// ErrDuplicate 表示唯一键冲突，用于支付幂等判定。
var ErrDuplicate = errors.New("duplicate key")

// PaymentRepo 支付与退款数据访问。
type PaymentRepo struct {
	db *gorm.DB
}

func NewPaymentRepo(db *gorm.DB) *PaymentRepo { return &PaymentRepo{db: db} }

func (r *PaymentRepo) WithTx(tx *gorm.DB) *PaymentRepo { return &PaymentRepo{db: tx} }

// InsertTransaction 幂等写入支付流水。
// 依赖 transaction_id 唯一索引：冲突即说明该笔支付已处理过，返回 ErrDuplicate。
// 不要改成「先查再插」，并发回调下必然重复入账。
func (r *PaymentRepo) InsertTransaction(ctx context.Context, t *model.PaymentTransaction) error {
	res := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(t)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDuplicate
	}
	return nil
}

// GetTransaction 按微信交易号查询。
func (r *PaymentRepo) GetTransaction(ctx context.Context, transactionID string) (*model.PaymentTransaction, error) {
	var t model.PaymentTransaction
	err := r.db.WithContext(ctx).Where("transaction_id = ?", transactionID).First(&t).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

// CreateRefund 写入退款单，out_refund_no 唯一保证不重复发起。
func (r *PaymentRepo) CreateRefund(ctx context.Context, rf *model.Refund) error {
	res := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(rf)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDuplicate
	}
	return nil
}

// UpdateRefundStatus 更新退款结果。
func (r *PaymentRepo) UpdateRefundStatus(ctx context.Context, outRefundNo, status string) error {
	fields := map[string]any{"status": status}
	if status == model.RefundSuccess {
		fields["refunded_at"] = gorm.Expr("NOW(3)")
	}
	return r.db.WithContext(ctx).Model(&model.Refund{}).
		Where("out_refund_no = ?", outRefundNo).Updates(fields).Error
}

// GetRefundByOutNo 按商户退款单号取退款单，不存在返回 nil。
func (r *PaymentRepo) GetRefundByOutNo(ctx context.Context, outRefundNo string) (*model.Refund, error) {
	var rf model.Refund
	err := r.db.WithContext(ctx).Where("out_refund_no = ?", outRefundNo).First(&rf).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rf, nil
}

// TransitRefund 退款单状态条件流转：只有当前状态在 from 内才更新，返回是否真的更新了。
// 回调会重复推送、也可能先于本地记账到达，靠条件更新保证每个终态只落一次。
// refundID 非空时顺手回写渠道退款号。
func (r *PaymentRepo) TransitRefund(ctx context.Context, outRefundNo string, from []string, to, refundID string) (bool, error) {
	fields := map[string]any{"status": to}
	if to == model.RefundSuccess {
		fields["refunded_at"] = gorm.Expr("NOW(3)")
	}
	if refundID != "" {
		fields["refund_id"] = refundID
	}
	res := r.db.WithContext(ctx).Model(&model.Refund{}).
		Where("out_refund_no = ? AND status IN ?", outRefundNo, from).
		Updates(fields)
	return res.RowsAffected > 0, res.Error
}
