package service

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

// MaxInsurancePolicies 家庭保单数量上限。
const MaxInsurancePolicies = 200

// InsurancePolicyView 解密后的保单视图。
type InsurancePolicyView struct {
	ID                 uint64    `json:"id"`
	Name               string    `json:"name"`
	Company            string    `json:"company"`
	MemberID           *uint64   `json:"member_id"`
	InsuredName        string    `json:"insured_name"`
	Category           string    `json:"category"`
	CategoryLabel      string    `json:"category_label"`
	Frequency          string    `json:"frequency"`
	FrequencyLabel     string    `json:"frequency_label"`
	AmountCents        int64     `json:"amount_cents"`
	AnnualPremiumCents int64     `json:"annual_premium_cents"`
	CoverageCents      int64     `json:"coverage_cents"`
	Version            uint32    `json:"version"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// InsurancePolicyInput 新增/更新保单输入。
type InsurancePolicyInput struct {
	Name          string  `json:"name"`
	Company       string  `json:"company"`
	MemberID      *uint64 `json:"member_id"`
	Category      string  `json:"category"`
	Frequency     string  `json:"frequency"`
	AmountCents   int64   `json:"amount_cents"`
	CoverageCents int64   `json:"coverage_cents"`
}

// InsurancePolicyUpdateInput 更新保单输入（携带客户端版本号做乐观锁）。
type InsurancePolicyUpdateInput struct {
	InsurancePolicyInput
	Version uint32 `json:"version"`
}

// validateInsurancePolicy 校验并归一化保单输入。
func validateInsurancePolicy(in *InsurancePolicyInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > MaxNameLen {
		return bizerr.New(bizerr.CodeInvalidArgument, "保险名称需为 1~64 个字符")
	}
	in.Company = strings.TrimSpace(in.Company)
	if in.Company == "" || len([]rune(in.Company)) > MaxNameLen {
		return bizerr.New(bizerr.CodeInvalidArgument, "保险公司需为 1~64 个字符")
	}
	if !domain.LedgerInsuranceCategoryValid(in.Category) {
		return bizerr.New(bizerr.CodeInvalidArgument, "保险分类不合法")
	}
	if in.Frequency == "" {
		in.Frequency = domain.LedgerInsuranceYearly
	}
	if !domain.LedgerInsuranceFrequencyValid(in.Frequency) {
		return bizerr.New(bizerr.CodeInvalidArgument, "缴费频率不合法")
	}
	if in.AmountCents <= 0 || in.AmountCents > MaxAmountCents {
		return bizerr.New(bizerr.CodeInvalidArgument, "缴费金额需大于 0 且不超过 1 亿元")
	}
	if in.CoverageCents <= 0 || in.CoverageCents > MaxAmountCents {
		return bizerr.New(bizerr.CodeInvalidArgument, "保额需大于 0 且不超过 1 亿元")
	}
	if hit := containsDirectIdentifier(in.Name + " " + in.Company); hit != "" {
		return bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
	}
	return nil
}

// CreateInsurancePolicy 新增保单（事务内：写保单 → 追加审计）。
func (s *Service) CreateInsurancePolicy(ctx context.Context, owner, traceID string, in InsurancePolicyInput) (*InsurancePolicyView, error) {
	if err := validateInsurancePolicy(&in); err != nil {
		return nil, err
	}
	var view *InsurancePolicyView
	err := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		count, err := tx.CountInsurancePolicies(ctx, owner)
		if err != nil {
			return err
		}
		if count >= MaxInsurancePolicies {
			return bizerr.New(bizerr.CodeInvalidArgument, "保单数量已达上限，请先删除不用的保单")
		}
		dek, keyVersion, err := s.dekFor(ctx, tx, owner)
		if err != nil {
			return err
		}
		insuredName, err := s.resolveMemberName(ctx, tx, owner, dek, in.MemberID)
		if err != nil {
			return err
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		now := s.nowUTC()
		row := &domain.LedgerInsurancePolicy{
			OwnerRef: owner, RowUID: rowUID, MemberID: in.MemberID,
			Category: in.Category, Frequency: in.Frequency,
			KeyVersion: keyVersion, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.fillInsurancePolicyCiphers(row, dek, in, insuredName); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.insurancePolicyRow(row).Canonical())
		if err := tx.CreateInsurancePolicy(ctx, row); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, owner, "insurance.create", "insurance_policy", strconv.FormatUint(row.ID, 10), traceID); err != nil {
			return err
		}
		view = insuranceView(row, in.Name, in.Company, insuredName, in.AmountCents, in.CoverageCents)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// UpdateInsurancePolicy 更新保单（乐观锁：版本不符返回 409）。
func (s *Service) UpdateInsurancePolicy(ctx context.Context, owner, traceID string, id uint64, in InsurancePolicyUpdateInput) (*InsurancePolicyView, error) {
	if err := validateInsurancePolicy(&in.InsurancePolicyInput); err != nil {
		return nil, err
	}
	var view *InsurancePolicyView
	err := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetInsurancePolicy(ctx, owner, id)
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
		insuredName, err := s.resolveMemberName(ctx, tx, owner, dek, in.MemberID)
		if err != nil {
			return err
		}
		expect := row.Version
		row.MemberID = in.MemberID
		row.Category = in.Category
		row.Frequency = in.Frequency
		row.KeyVersion = keyVersion
		row.Version = expect + 1
		row.UpdatedAt = s.nowUTC()
		if err := s.fillInsurancePolicyCiphers(row, dek, in.InsurancePolicyInput, insuredName); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.insurancePolicyRow(row).Canonical())
		ok, err := tx.UpdateInsurancePolicy(ctx, row, expect)
		if err != nil {
			return err
		}
		if !ok {
			return bizerr.New(bizerr.CodeConflict, "该记录已被修改，请刷新后重试")
		}
		if err := tx.AppendAudit(ctx, owner, "insurance.update", "insurance_policy", strconv.FormatUint(row.ID, 10), traceID); err != nil {
			return err
		}
		view = insuranceView(row, in.Name, in.Company, insuredName, in.AmountCents, in.CoverageCents)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// DeleteInsurancePolicy 删除保单。
func (s *Service) DeleteInsurancePolicy(ctx context.Context, owner, traceID string, id uint64) error {
	return s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		row, err := tx.GetInsurancePolicy(ctx, owner, id)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound()
		}
		if err := tx.DeleteInsurancePolicy(ctx, owner, id); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, owner, "insurance.delete", "insurance_policy", strconv.FormatUint(id, 10), traceID)
	})
}

// ListInsurancePolicies 列出保单（解密后按更新时间倒序）。
func (s *Service) ListInsurancePolicies(ctx context.Context, owner string) ([]InsurancePolicyView, error) {
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	return s.loadInsurancePolicies(ctx, s.repo, owner)
}

// loadInsurancePolicies 读取并逐行校验 MAC、解密；按更新时间倒序。
func (s *Service) loadInsurancePolicies(ctx context.Context, repo *repository.Repository, owner string) ([]InsurancePolicyView, error) {
	rows, err := repo.ListInsurancePolicies(ctx, owner)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []InsurancePolicyView{}, nil
	}
	dek, _, err := s.dekFor(ctx, repo, owner)
	if err != nil {
		return nil, err
	}
	out := make([]InsurancePolicyView, 0, len(rows))
	for i := range rows {
		view, err := s.openInsurancePolicy(dek, &rows[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *view)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out, nil
}

// openInsurancePolicy 校验行 MAC 后解密单个保单。
func (s *Service) openInsurancePolicy(dek []byte, row *domain.LedgerInsurancePolicy) (*InsurancePolicyView, error) {
	if !s.keys.VerifyInsurancePolicyMAC(s.insurancePolicyRow(row), row.RowMAC) {
		return nil, bizerr.New(bizerr.CodeInternal, "数据完整性校验失败")
	}
	read := func(cipher []byte, field string) (string, error) {
		plain, err := s.keys.Open(dek, cipher, security.BuildAAD(row.OwnerRef, row.RowUID, field))
		if err != nil {
			return "", bizerr.New(bizerr.CodeInternal, "数据解密失败")
		}
		return string(plain), nil
	}
	name, err := read(row.NameCipher, "name")
	if err != nil {
		return nil, err
	}
	company, err := read(row.CompanyCipher, "company")
	if err != nil {
		return nil, err
	}
	insured, err := read(row.InsuredCipher, "insured_name")
	if err != nil {
		return nil, err
	}
	premiumRaw, err := read(row.PremiumCipher, "premium")
	if err != nil {
		return nil, err
	}
	premium, err := strconv.ParseInt(premiumRaw, 10, 64)
	if err != nil {
		return nil, bizerr.New(bizerr.CodeInternal, "数据格式损坏")
	}
	// 旧保单没有保额字段，缺失密文按 0 处理。
	var coverage int64
	if len(row.CoverageCipher) > 0 {
		coverageRaw, err := read(row.CoverageCipher, "coverage")
		if err != nil {
			return nil, err
		}
		coverage, err = strconv.ParseInt(coverageRaw, 10, 64)
		if err != nil {
			return nil, bizerr.New(bizerr.CodeInternal, "数据格式损坏")
		}
	}
	return insuranceView(row, name, company, insured, premium, coverage), nil
}

// insuranceView 组装保单视图并折算每年保费。
func insuranceView(row *domain.LedgerInsurancePolicy, name, company, insured string, amountCents, coverageCents int64) *InsurancePolicyView {
	months := domain.LedgerInsuranceFrequencyMonths(row.Frequency)
	if months <= 0 {
		months = 1
	}
	return &InsurancePolicyView{
		ID: row.ID, Name: name, Company: company,
		MemberID: row.MemberID, InsuredName: insured,
		Category: row.Category, CategoryLabel: domain.LedgerInsuranceCategoryLabel(row.Category),
		Frequency: row.Frequency, FrequencyLabel: domain.LedgerInsuranceFrequencyLabel(row.Frequency),
		AmountCents: amountCents, AnnualPremiumCents: amountCents * int64(months),
		CoverageCents: coverageCents,
		Version:       row.Version, UpdatedAt: row.UpdatedAt,
	}
}

// fillInsurancePolicyCiphers 加密保单全部敏感字段。
func (s *Service) fillInsurancePolicyCiphers(row *domain.LedgerInsurancePolicy, dek []byte, in InsurancePolicyInput, insuredName string) error {
	seal := func(plain, field string) ([]byte, error) {
		return s.keys.Seal(dek, []byte(plain), security.BuildAAD(row.OwnerRef, row.RowUID, field))
	}
	var err error
	if row.NameCipher, err = seal(in.Name, "name"); err != nil {
		return err
	}
	if row.CompanyCipher, err = seal(in.Company, "company"); err != nil {
		return err
	}
	if row.InsuredCipher, err = seal(insuredName, "insured_name"); err != nil {
		return err
	}
	if row.PremiumCipher, err = seal(strconv.FormatInt(in.AmountCents, 10), "premium"); err != nil {
		return err
	}
	if row.CoverageCipher, err = seal(strconv.FormatInt(in.CoverageCents, 10), "coverage"); err != nil {
		return err
	}
	return nil
}

func (s *Service) insurancePolicyRow(row *domain.LedgerInsurancePolicy) security.InsurancePolicyRow {
	var memberID uint64
	if row.MemberID != nil {
		memberID = *row.MemberID
	}
	return security.InsurancePolicyRow{
		OwnerRef: row.OwnerRef, RowUID: row.RowUID, Category: row.Category, Frequency: row.Frequency,
		MemberID: memberID, KeyVersion: row.KeyVersion, Version: row.Version, UpdatedAt: row.UpdatedAt,
		NameCipher: row.NameCipher, CompanyCipher: row.CompanyCipher,
		InsuredCipher: row.InsuredCipher, PremiumCipher: row.PremiumCipher,
		CoverageCipher: row.CoverageCipher,
	}
}
