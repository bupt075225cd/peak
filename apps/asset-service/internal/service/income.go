package service

import (
	"context"
	"strconv"
	"strings"
	"time"

	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

// IncomeEntryInput 新增/更新收支流水的输入。
type IncomeEntryInput struct {
	OccurDate   string `json:"occur_date"`
	Direction   string `json:"direction"`
	Category    string `json:"category"`
	SubType     string `json:"sub_type"`
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note"`
}

// IncomeEntryUpdate 更新输入，携带客户端版本号做乐观锁。
type IncomeEntryUpdate struct {
	IncomeEntryInput
	Version uint32 `json:"version"`
}

// IncomeEntryView 解密后的收支流水视图。
type IncomeEntryView struct {
	ID           uint64    `json:"id"`
	Year         string    `json:"year"`
	OccurDate    string    `json:"occur_date"`
	Direction    string    `json:"direction"`
	Category     string    `json:"category"`
	CategoryName string    `json:"category_label"`
	SubType      string    `json:"sub_type"`
	SubTypeName  string    `json:"sub_type_label"`
	AmountCents  int64     `json:"amount_cents"`
	Note         string    `json:"note"`
	Version      uint32    `json:"version"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// IncomeBreakdown 子类聚合。
type IncomeBreakdown struct {
	Category    string `json:"category"`
	SubType     string `json:"sub_type"`
	Label       string `json:"label"`
	Direction   string `json:"direction"`
	AmountCents int64  `json:"amount_cents"`
	Count       int    `json:"count"`
	IsPassive   bool   `json:"is_passive"`
}

// IncomeSummary 年度收支汇总与指标。
//
// 比率以小数返回，分母为 0 时返回 null（前端展示为「—」），
// 避免把除零结果伪装成 0%。
type IncomeSummary struct {
	Year               string            `json:"year"`
	TotalIncomeCents   int64             `json:"total_income_cents"`
	TotalExpenseCents  int64             `json:"total_expense_cents"`
	FixedExpenseCents  int64             `json:"fixed_expense_cents"`
	PassiveIncomeCents int64             `json:"passive_income_cents"`
	BalanceCents       int64             `json:"balance_cents"`
	FixedExpenseRatio  *float64          `json:"fixed_expense_ratio"`
	SurplusRatio       *float64          `json:"surplus_ratio"`
	FinancialFreedom   *float64          `json:"financial_freedom"`
	EntryCount         int               `json:"entry_count"`
	Breakdown          []IncomeBreakdown `json:"breakdown"`
	Entries            []IncomeEntryView `json:"entries"`
}

// CreateIncomeEntry 新增收支流水（事务内：写流水 → 追加审计）。
func (s *Service) CreateIncomeEntry(ctx context.Context, owner, traceID string, in IncomeEntryInput) (*IncomeEntryView, error) {
	if err := validateIncomeEntry(&in); err != nil {
		return nil, err
	}
	var view *IncomeEntryView
	err := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		count, err := tx.CountIncomeEntries(ctx, owner)
		if err != nil {
			return err
		}
		if count >= int64(s.opts.MaxItems) {
			return bizerr.New(bizerr.CodeInvalidArgument, "收支流水数量已达上限，请先删除历史记录")
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		now := s.nowUTC()
		row := &domain.LedgerIncomeEntry{
			OwnerRef: owner, RowUID: rowUID, Year: domain.LedgerIncomeYear(in.OccurDate),
			OccurDate: in.OccurDate, Direction: in.Direction, Category: in.Category,
			KeyVersion: keyVersion, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.fillIncomeCiphers(row, dek, in); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.incomeRow(row).Canonical())
		if err := tx.CreateIncomeEntry(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "income.create", "income", strconv.FormatUint(row.ID, 10), traceID); err != nil {
			return err
		}
		view = incomeView(row, in)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// UpdateIncomeEntry 更新收支流水（乐观锁：版本不符返回 409）。
func (s *Service) UpdateIncomeEntry(ctx context.Context, owner, traceID string, id uint64, in IncomeEntryUpdate) (*IncomeEntryView, error) {
	if err := validateIncomeEntry(&in.IncomeEntryInput); err != nil {
		return nil, err
	}
	var view *IncomeEntryView
	err := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetIncomeEntry(ctx, owner, id)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if in.Version != 0 && row.Version != in.Version {
			return bizerr.New(bizerr.CodeConflict, "该记录已被修改，请刷新后重试")
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		expect := row.Version
		row.Year = domain.LedgerIncomeYear(in.OccurDate)
		row.OccurDate = in.OccurDate
		row.Direction = in.Direction
		row.Category = in.Category
		row.KeyVersion = keyVersion
		row.Version = expect + 1
		row.UpdatedAt = s.nowUTC()
		if err := s.fillIncomeCiphers(row, dek, in.IncomeEntryInput); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.incomeRow(row).Canonical())
		ok, err := tx.UpdateIncomeEntry(ctx, row, expect)
		if err != nil {
			return err
		}
		if !ok {
			return bizerr.New(bizerr.CodeConflict, "该记录已被修改，请刷新后重试")
		}
		if err := tx.AppendAudit(ctx, owner, "income.update", "income", strconv.FormatUint(row.ID, 10), traceID); err != nil {
			return err
		}
		view = incomeView(row, in.IncomeEntryInput)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// DeleteIncomeEntry 删除收支流水。
func (s *Service) DeleteIncomeEntry(ctx context.Context, owner, traceID string, id uint64) error {
	return s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetIncomeEntry(ctx, owner, id)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if err := tx.DeleteIncomeEntry(ctx, owner, id); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, owner, "income.delete", "income", strconv.FormatUint(id, 10), traceID)
	})
}

// IncomeSummary 汇总某年度收支并计算利润表指标。
func (s *Service) IncomeSummary(ctx context.Context, owner, year string) (*IncomeSummary, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	year = normalizeIncomeYear(year, s.now())
	views, err := s.loadIncomeEntries(ctx, s.repo, owner, year)
	if err != nil {
		return nil, err
	}
	out := &IncomeSummary{Year: year, Entries: views, Breakdown: []IncomeBreakdown{}}
	breakdown := map[string]*IncomeBreakdown{}
	for _, v := range views {
		out.EntryCount++
		if v.Direction == domain.LedgerIncomeDirectionIncome {
			out.TotalIncomeCents += v.AmountCents
			if domain.LedgerIncomeSubTypeIsPassive(v.Category, v.SubType) {
				out.PassiveIncomeCents += v.AmountCents
			}
		} else {
			out.TotalExpenseCents += v.AmountCents
			out.FixedExpenseCents += v.AmountCents
		}
		key := v.Category + "\x1f" + v.SubType
		item, ok := breakdown[key]
		if !ok {
			item = &IncomeBreakdown{
				Category: v.Category, SubType: v.SubType, Label: v.SubTypeName,
				Direction: v.Direction, IsPassive: domain.LedgerIncomeSubTypeIsPassive(v.Category, v.SubType),
			}
			breakdown[key] = item
		}
		item.AmountCents += v.AmountCents
		item.Count++
	}
	for _, item := range breakdown {
		out.Breakdown = append(out.Breakdown, *item)
	}
	out.BalanceCents = out.TotalIncomeCents - out.TotalExpenseCents
	out.FixedExpenseRatio = ratioOrNil(out.FixedExpenseCents, out.TotalIncomeCents)
	out.SurplusRatio = ratioOrNil(out.BalanceCents, out.TotalIncomeCents)
	out.FinancialFreedom = ratioOrNil(out.PassiveIncomeCents, out.FixedExpenseCents)
	return out, nil
}

// loadIncomeEntries 读取指定年度流水，逐行校验 MAC 后解密。
func (s *Service) loadIncomeEntries(ctx context.Context, repo *repository.Repository, owner, year string) ([]IncomeEntryView, error) {
	rows, err := repo.ListIncomeEntries(ctx, owner, year)
	if err != nil {
		return nil, err
	}
	return s.openIncomeEntries(ctx, repo, owner, rows)
}

// openIncomeEntries 解密流水行（导出与按年查询共用）。
func (s *Service) openIncomeEntries(ctx context.Context, repo *repository.Repository, owner string, rows []domain.LedgerIncomeEntry) ([]IncomeEntryView, error) {
	if len(rows) == 0 {
		return []IncomeEntryView{}, nil
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	out := make([]IncomeEntryView, 0, len(rows))
	for i := range rows {
		view, err := s.openIncomeEntry(dek, &rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	return out, nil
}

// openIncomeEntry 校验行 MAC 后解密单条流水。
func (s *Service) openIncomeEntry(dek []byte, row *domain.LedgerIncomeEntry) (*IncomeEntryView, error) {
	if !s.keys.VerifyIncomeMAC(s.incomeRow(row), row.RowMAC) {
		return nil, bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
	}
	read := func(cipher []byte, field string) (string, error) {
		plain, err := s.keys.Open(dek, cipher, security.BuildAAD(row.OwnerRef, row.RowUID, field))
		if err != nil {
			return "", bizerr.New(bizerr.CodeInternal, "数据解密失败")
		}
		return string(plain), nil
	}
	sub, err := read(row.SubCipher, "sub_type")
	if err != nil {
		return nil, err
	}
	amountRaw, err := read(row.AmtCipher, "amount")
	if err != nil {
		return nil, err
	}
	note, err := read(row.NoteCipher, "note")
	if err != nil {
		return nil, err
	}
	amount, err := strconv.ParseInt(amountRaw, 10, 64)
	if err != nil {
		return nil, bizerr.New(bizerr.CodeInternal, "数据格式损坏")
	}
	return &IncomeEntryView{
		ID: row.ID, Year: row.Year, OccurDate: row.OccurDate,
		Direction: row.Direction, Category: row.Category,
		CategoryName: domain.LedgerIncomeCategoryLabel(row.Category),
		SubType:      sub, SubTypeName: domain.LedgerIncomeSubTypeLabel(sub),
		AmountCents: amount, Note: note, Version: row.Version, UpdatedAt: row.UpdatedAt,
	}, nil
}

// fillIncomeCiphers 加密子类、金额与备注。
func (s *Service) fillIncomeCiphers(row *domain.LedgerIncomeEntry, dek []byte, in IncomeEntryInput) error {
	seal := func(plain, field string) ([]byte, error) {
		return s.keys.Seal(dek, []byte(plain), security.BuildAAD(row.OwnerRef, row.RowUID, field))
	}
	var err error
	if row.SubCipher, err = seal(in.SubType, "sub_type"); err != nil {
		return err
	}
	if row.AmtCipher, err = seal(strconv.FormatInt(in.AmountCents, 10), "amount"); err != nil {
		return err
	}
	if row.NoteCipher, err = seal(in.Note, "note"); err != nil {
		return err
	}
	return nil
}

func (s *Service) incomeRow(row *domain.LedgerIncomeEntry) security.IncomeRow {
	return security.IncomeRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, Year: row.Year, OccurDate: row.OccurDate,
		Direction: row.Direction, Category: row.Category, KeyVersion: row.KeyVersion,
		Version: row.Version, UpdatedAt: row.UpdatedAt,
		SubCipher: row.SubCipher, AmtCipher: row.AmtCipher, NoteCipher: row.NoteCipher,
	}
}

func incomeView(row *domain.LedgerIncomeEntry, in IncomeEntryInput) *IncomeEntryView {
	return &IncomeEntryView{
		ID: row.ID, Year: row.Year, OccurDate: row.OccurDate,
		Direction: row.Direction, Category: row.Category,
		CategoryName: domain.LedgerIncomeCategoryLabel(row.Category),
		SubType:      in.SubType, SubTypeName: domain.LedgerIncomeSubTypeLabel(in.SubType),
		AmountCents: in.AmountCents, Note: in.Note, Version: row.Version, UpdatedAt: row.UpdatedAt,
	}
}

// validateIncomeEntry 校验并归一化收支流水输入。
func validateIncomeEntry(in *IncomeEntryInput) error {
	in.OccurDate = strings.TrimSpace(in.OccurDate)
	date, err := time.Parse("2006-01-02", in.OccurDate)
	if err != nil {
		return bizerr.New(bizerr.CodeInvalidArgument, "请选择有效的收支日期")
	}
	year := date.Year()
	if year < 2000 || year > 2100 {
		return bizerr.New(bizerr.CodeInvalidArgument, "收支日期需在 2000~2100 年之间")
	}
	if !isIncomeCategory(in.Category) {
		return bizerr.New(bizerr.CodeInvalidArgument, "收支大类不合法")
	}
	expected := domain.LedgerIncomeDirectionForCategory(in.Category)
	if in.Direction == "" {
		in.Direction = expected
	}
	if in.Direction != expected {
		return bizerr.New(bizerr.CodeInvalidArgument, "收支类型与收支大类不匹配")
	}
	in.SubType = strings.TrimSpace(in.SubType)
	if in.SubType == "" || !domain.LedgerIncomeSubTypeBelongsTo(in.Category, in.SubType) {
		return bizerr.New(bizerr.CodeInvalidArgument, "收支子类与收支大类不匹配")
	}
	if in.AmountCents <= 0 || in.AmountCents > MaxAmountCents {
		return bizerr.New(bizerr.CodeInvalidArgument, "金额需大于 0 且不超过 1 亿元")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > MaxNoteLen {
		return bizerr.New(bizerr.CodeInvalidArgument, "备注不超过 200 个字符")
	}
	if hit := containsDirectIdentifier(in.Note); hit != "" {
		return bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
	}
	return nil
}

func isIncomeCategory(key string) bool {
	for _, c := range domain.LedgerIncomeCategories() {
		if c.Key == key {
			return true
		}
	}
	return false
}

// normalizeIncomeYear 校验年度参数，缺省或非法时回退到当前年度。
func normalizeIncomeYear(year string, now time.Time) string {
	year = strings.TrimSpace(year)
	if len(year) != 4 {
		return now.Format("2006")
	}
	if _, err := strconv.Atoi(year); err != nil {
		return now.Format("2006")
	}
	return year
}

// ratioOrNil 返回 numerator / denominator；分母非正时返回 nil。
func ratioOrNil(numerator, denominator int64) *float64 {
	if denominator <= 0 {
		return nil
	}
	value := float64(numerator) / float64(denominator)
	return &value
}
