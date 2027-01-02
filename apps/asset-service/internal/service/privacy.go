package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

// ConsentView 单独同意状态。
type ConsentView struct {
	PolicyVersion string     `json:"policy_version"`
	Required      bool       `json:"required"`
	ConsentedAt   *time.Time `json:"consented_at"`
}

// ConsentStatus 查询当前政策版本的同意状态。
func (s *Service) ConsentStatus(ctx context.Context, owner string) (*ConsentView, error) {
	consent, err := s.repo.GetConsent(ctx, owner, domain.LedgerConsentPolicyVersion)
	if err != nil {
		return nil, err
	}
	view := &ConsentView{PolicyVersion: domain.LedgerConsentPolicyVersion, Required: consent == nil}
	if consent != nil {
		at := consent.ConsentedAt
		view.ConsentedAt = &at
	}
	return view, nil
}

// AcceptConsent 记录敏感个人信息处理的单独同意（仅存 IP 哈希）。
func (s *Service) AcceptConsent(ctx context.Context, owner, version, ip, traceID string) (*ConsentView, error) {
	if version != "" && version != domain.LedgerConsentPolicyVersion {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "告知版本已更新，请刷新页面后重新阅读")
	}
	consent := &domain.LedgerConsent{
		OwnerRef: owner, PolicyVersion: domain.LedgerConsentPolicyVersion,
		IPHash: s.keys.HashIP(ip), ConsentedAt: s.now().UTC(),
	}
	if err := s.repo.CreateConsent(ctx, consent); err != nil {
		return nil, err
	}
	if err := s.repo.AppendAudit(ctx, owner, "privacy.consent", "consent", domain.LedgerConsentPolicyVersion, traceID); err != nil {
		return nil, err
	}
	at := consent.ConsentedAt
	return &ConsentView{
		PolicyVersion: domain.LedgerConsentPolicyVersion, Required: false, ConsentedAt: &at,
	}, nil
}

// CashflowAutoRecordView 现金流月度追踪自动生成标记（导出/恢复用）。
type CashflowAutoRecordView struct {
	ItemID uint64 `json:"item_id"`
	Month  string `json:"month"`
}

// ExportPayload 全量导出载荷（个人信息可携带权）。
type ExportPayload struct {
	ExportedAt    time.Time       `json:"exported_at"`
	PolicyVersion string          `json:"policy_version"`
	Notice        string          `json:"notice"`
	Items         []ItemView      `json:"items"`
	Members       []MemberView    `json:"members"`
	Snapshots     []SnapshotView  `json:"snapshots"`
	Valuations    []ValuationView `json:"valuations"`
	CashFlows     []CashFlowView  `json:"cash_flows"`
	// CashflowItems / CashflowEntries 年度现金流预算项与项目级月度记录。
	CashflowItems       []CashflowItemView       `json:"cashflow_items"`
	CashflowEntries     []CashflowEntryView      `json:"cashflow_entries"`
	CashflowAutoRecords []CashflowAutoRecordView `json:"cashflow_auto_records"`
	// InsurancePolicies 家庭保险保单。
	InsurancePolicies []InsurancePolicyView `json:"insurance_policies"`
	// PortfolioAssets / Trades / CashAccounts / CashAdjustments 投资组合数据。
	PortfolioAssets  []AssetView           `json:"portfolio_assets"`
	Trades           []TradeView           `json:"trades"`
	CashAccounts     []CashAccountView     `json:"cash_accounts"`
	CashAdjustments  []CashAdjustmentView  `json:"cash_adjustments"`
	ShareAdjustments []ShareAdjustmentView `json:"share_adjustments"`
	Consent          *domain.LedgerConsent `json:"consent,omitempty"`
	Audit            []ExportAuditEntry    `json:"audit"`
}

// ExportAuditEntry 导出时的审计摘要（不含金额）。
type ExportAuditEntry struct {
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	CreatedAt time.Time `json:"created_at"`
}

// Export 导出该用户全部账本数据（口令加密的 JSON 信封），并记录审计事件。
//
// 导出文件离开服务端由用户自持，统一以口令派生密钥（Argon2id + AES-256-GCM）
// 加密后交付，文件在用户设备、网盘或备份中均为密文；口令只在本次请求内存中
// 使用，不落库、不写日志。按 owner 限频，计数包含失败尝试。
func (s *Service) Export(ctx context.Context, owner, traceID, passphrase string) ([]byte, string, error) {
	if err := s.allowPrivacyOp(privacyOpExport, owner); err != nil {
		return nil, "", err
	}
	if err := security.ValidateExportPassphrase(passphrase); err != nil {
		return nil, "", bizerr.New(bizerr.CodeInvalidArgument, "导出口令需为 8~128 个字符")
	}
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, "", err
	}
	views, err := s.loadItems(ctx, s.repo, owner)
	if err != nil {
		return nil, "", err
	}
	members, err := s.ListMembers(ctx, owner)
	if err != nil {
		return nil, "", err
	}
	snapshots, err := s.Snapshots(ctx, owner, "all")
	if err != nil {
		return nil, "", err
	}
	valuations, err := s.ListValuations(ctx, owner)
	if err != nil {
		return nil, "", err
	}
	cashFlows, err := s.ListCashFlows(ctx, owner)
	if err != nil {
		return nil, "", err
	}
	cashflowItems, err := s.loadCashflowItems(ctx, s.repo, owner)
	if err != nil {
		return nil, "", err
	}
	cashflowEntries, err := s.loadAllCashflowEntries(ctx, s.repo, owner)
	if err != nil {
		return nil, "", err
	}
	autoRecords, err := s.repo.ListAllCashflowAutoRecords(ctx, owner)
	if err != nil {
		return nil, "", err
	}
	cashflowAutoRecords := make([]CashflowAutoRecordView, 0, len(autoRecords))
	for _, mark := range autoRecords {
		cashflowAutoRecords = append(cashflowAutoRecords, CashflowAutoRecordView{
			ItemID: mark.ItemID, Month: mark.Month,
		})
	}
	insurancePolicies, err := s.loadInsurancePolicies(ctx, s.repo, owner)
	if err != nil {
		return nil, "", err
	}
	portfolioAssets, err := s.ListAssets(ctx, owner)
	if err != nil {
		return nil, "", err
	}
	trades, err := s.ListTrades(ctx, owner)
	if err != nil {
		return nil, "", err
	}
	cashAccounts, err := s.loadCashAccounts(ctx, owner)
	if err != nil {
		return nil, "", err
	}
	cashAdjustments, err := s.ListCashAdjustments(ctx, owner)
	if err != nil {
		return nil, "", err
	}
	shareAdjustments, err := s.ListShareAdjustments(ctx, owner)
	if err != nil {
		return nil, "", err
	}
	consent, err := s.repo.GetConsent(ctx, owner, domain.LedgerConsentPolicyVersion)
	if err != nil {
		return nil, "", err
	}
	logs, err := s.repo.ListAuditLogs(ctx, owner)
	if err != nil {
		return nil, "", err
	}
	audit := make([]ExportAuditEntry, 0, len(logs))
	for _, l := range logs {
		audit = append(audit, ExportAuditEntry{Action: l.Action, Target: l.TargetType + ":" + l.TargetID, CreatedAt: l.CreatedAt})
	}
	payload := ExportPayload{
		ExportedAt: s.now().UTC(), PolicyVersion: domain.LedgerConsentPolicyVersion,
		Notice: "本文件含家庭资产明细，请妥善保管；外币金额已按汇率折算为人民币，原始金额保留录入币种。",
		Items:  views, Members: members, Snapshots: snapshots,
		Valuations: valuations, CashFlows: cashFlows,
		CashflowItems: cashflowItems, CashflowEntries: cashflowEntries,
		CashflowAutoRecords: cashflowAutoRecords,
		InsurancePolicies:   insurancePolicies,
		PortfolioAssets:     portfolioAssets, Trades: trades,
		CashAccounts: cashAccounts, CashAdjustments: cashAdjustments,
		ShareAdjustments: shareAdjustments,
		Consent:          consent, Audit: audit,
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, "", err
	}
	sealed, err := security.SealExportEnvelope(passphrase, raw)
	if err != nil {
		return nil, "", err
	}
	if err := s.repo.AppendAudit(ctx, owner, "privacy.export", "owner", owner[:8], traceID); err != nil {
		return nil, "", err
	}
	// 文件名只含日期，避免经由文件名泄露任何资产信息。
	filename := fmt.Sprintf("家庭资产账本-导出-%s.json", s.now().UTC().Format("20060102"))
	return sealed, filename, nil
}

// DeletionView 注销申请状态。
type DeletionView struct {
	Status       string     `json:"status"`
	RequestedAt  *time.Time `json:"requested_at"`
	ExecuteAfter *time.Time `json:"execute_after"`
	DaysLeft     int        `json:"days_left"`
}

// DeletionStatus 查询注销状态（已过期未清扫时按 days_left=0 返回）。
func (s *Service) DeletionStatus(ctx context.Context, owner string) (*DeletionView, error) {
	req, err := s.repo.GetDeletion(ctx, owner)
	if err != nil {
		return nil, err
	}
	if req == nil || req.Status != domain.LedgerDeletionPending {
		return &DeletionView{Status: "none"}, nil
	}
	days := int(time.Until(req.ExecuteAfter).Hours() / 24)
	if days < 0 {
		days = 0
	}
	requested, after := req.RequestedAt, req.ExecuteAfter
	return &DeletionView{
		Status: req.Status, RequestedAt: &requested, ExecuteAfter: &after, DaysLeft: days,
	}, nil
}

// RequestDeletion 申请注销：7 天冷静期内可撤销，到期执行密码学删除。
func (s *Service) RequestDeletion(ctx context.Context, owner, traceID string) (*DeletionView, error) {
	now := s.now().UTC()
	req := &domain.LedgerDeletionRequest{
		OwnerRef: owner, Status: domain.LedgerDeletionPending,
		RequestedAt: now, ExecuteAfter: now.AddDate(0, 0, s.opts.DeletionGraceDays), UpdatedAt: now,
	}
	if err := s.repo.UpsertDeletion(ctx, req); err != nil {
		return nil, err
	}
	if err := s.repo.AppendAudit(ctx, owner, "privacy.deletion.request", "owner", owner[:8], traceID); err != nil {
		return nil, err
	}
	requested, after := req.RequestedAt, req.ExecuteAfter
	return &DeletionView{
		Status: req.Status, RequestedAt: &requested, ExecuteAfter: &after,
		DaysLeft: s.opts.DeletionGraceDays,
	}, nil
}

// CancelDeletion 撤销注销（冷静期内）。
func (s *Service) CancelDeletion(ctx context.Context, owner, traceID string) (*DeletionView, error) {
	req, err := s.repo.GetDeletion(ctx, owner)
	if err != nil {
		return nil, err
	}
	if req == nil || req.Status != domain.LedgerDeletionPending {
		return &DeletionView{Status: "none"}, nil
	}
	req.Status = domain.LedgerDeletionCancelled
	req.UpdatedAt = s.now().UTC()
	if err := s.repo.UpsertDeletion(ctx, req); err != nil {
		return nil, err
	}
	if err := s.repo.AppendAudit(ctx, owner, "privacy.deletion.cancel", "owner", owner[:8], traceID); err != nil {
		return nil, err
	}
	return &DeletionView{Status: req.Status}, nil
}

// PurgeNow 立即执行密码学删除（需新鲜令牌）。
func (s *Service) PurgeNow(ctx context.Context, owner, traceID string) error {
	if err := s.repo.AppendAudit(ctx, owner, "privacy.deletion.purge", "owner", owner[:8], traceID); err != nil {
		return err
	}
	return s.repo.PurgeOwner(ctx, owner)
}

// PurgeDue 清扫已到期注销（供定时任务调用），返回处理数量。
func (s *Service) PurgeDue(ctx context.Context) (int, error) {
	reqs, err := s.repo.ListDueDeletions(ctx, s.now().UTC(), 50)
	if err != nil {
		return 0, err
	}
	purged := 0
	for _, req := range reqs {
		if err := s.repo.PurgeOwner(ctx, req.OwnerRef); err != nil {
			continue
		}
		purged++
	}
	return purged, nil
}
