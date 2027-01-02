package service

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

// 导入模式：replace 覆盖当前账本中的导出范围数据；merge 追加导入。
const (
	ImportModeReplace = "replace"
	ImportModeMerge   = "merge"
)

// ImportResult 导入恢复的统计结果。
type ImportResult struct {
	Mode                string `json:"mode"`
	Items               int    `json:"items"`
	Members             int    `json:"members"`
	Snapshots           int    `json:"snapshots"`
	Valuations          int    `json:"valuations"`
	CashFlows           int    `json:"cash_flows"`
	CashflowItems       int    `json:"cashflow_items"`
	CashflowEntries     int    `json:"cashflow_entries"`
	CashflowAutoRecords int    `json:"cashflow_auto_records"`
	InsurancePolicies   int    `json:"insurance_policies"`
	PortfolioAssets     int    `json:"portfolio_assets"`
	Trades              int    `json:"trades"`
	CashAccounts        int    `json:"cash_accounts"`
	CashAdjustments     int    `json:"cash_adjustments"`
	ShareAdjustments    int    `json:"share_adjustments"`
}

var snapshotPeriodRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// 导入前的规范化中间结构：所有校验在清空或写入前完成。
type (
	importMember struct {
		oldID     uint64
		name      string
		sortOrder int
		visible   bool
	}
	importItem struct {
		oldMemberID *uint64
		memberName  string
		input       ItemInput
	}
	importValuation struct {
		date   string
		cents  int64
		reason string
	}
	importCashFlow struct {
		oldMemberID *uint64
		memberName  string
		date        string
		direction   string
		cents       int64
		note        string
	}
	importCashflowItem struct {
		oldID     uint64
		sortOrder int
		input     CashflowItemInput
	}
	importCashflowEntry struct {
		oldItemID uint64
		direction string
		month     string
		cents     int64
		note      string
	}
	importSnapshot struct {
		period  string
		payload SnapshotPayload
	}
	importInsurancePolicy struct {
		oldMemberID *uint64
		memberName  string
		input       InsurancePolicyInput
	}
	importCashflowAutoRecord struct {
		oldItemID uint64
		month     string
	}
)

// Import 从导出的 JSON 恢复账本数据。
//
// 新版导出文件为口令加密信封（需携带导出时设置的口令解密）；历史明文导出文件
// 仍可直接导入（passphrase 忽略）。口令错误或文件损坏统一按参数错误拒绝，
// 不区分具体原因，避免给暴力试错提供反馈。
// 导入时使用当前用户的 DEK 重新加密并重算全部行 MAC，为每条记录生成新的
// RowUID；ID、版本、时间戳与行 MAC 均不信任文件内容。
// consent 与 audit 字段只读不导入，避免伪造同意留痕或审计链。
func (s *Service) Import(ctx context.Context, owner, traceID string, raw []byte, mode, passphrase string) (*ImportResult, error) {
	if err := s.allowPrivacyOp(privacyOpImport, owner); err != nil {
		return nil, err
	}
	if err := s.ensureConsent(ctx, s.repo, owner); err != nil {
		return nil, err
	}
	mode = strings.TrimSpace(mode)
	if mode == "" {
		mode = ImportModeReplace
	}
	if mode != ImportModeReplace && mode != ImportModeMerge {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "导入模式不合法")
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "导入文件为空")
	}
	if security.IsEncryptedExport(raw) {
		if len(strings.TrimSpace(passphrase)) == 0 {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "该导出文件已加密，请输入导出时设置的口令")
		}
		plain, err := security.OpenExportEnvelope(passphrase, raw)
		if err != nil {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "导出口令错误或文件已损坏")
		}
		raw = plain
	}
	var payload ExportPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "导入文件不是有效的账本导出 JSON")
	}
	if payload.ExportedAt.IsZero() {
		return nil, bizerr.New(bizerr.CodeInvalidArgument, "导入文件缺少导出时间，无法确认为账本导出文件")
	}

	result := &ImportResult{Mode: mode}
	err := s.repo.Transaction(ctx, func(tx *repository.Repository) error {
		if err := s.ensureConsent(ctx, tx, owner); err != nil {
			return err
		}
		prepared, err := s.validateImportPayload(&payload)
		if err != nil {
			return err
		}
		if err := s.checkImportLimits(ctx, tx, owner, mode, prepared); err != nil {
			return err
		}
		if mode == ImportModeReplace {
			if err := tx.ClearLedgerData(ctx, owner); err != nil {
				return err
			}
		}
		return s.writeImported(ctx, tx, owner, traceID, prepared, result)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

type preparedImport struct {
	members             []importMember
	items               []importItem
	valuations          []importValuation
	cashFlows           []importCashFlow
	cashflowItems       []importCashflowItem
	cashflowEntries     []importCashflowEntry
	cashflowAutoRecords []importCashflowAutoRecord
	insurancePolicies   []importInsurancePolicy
	portfolioAssets     []importAsset
	trades              []importTrade
	cashAccounts        []importCashAccount
	cashAdjustments     []importCashAdjustment
	shareAdjustments    []importShareAdjustment
	snapshots           []importSnapshot
}

// validateImportPayload 校验并归一化导出载荷；不访问数据库。
func (s *Service) validateImportPayload(payload *ExportPayload) (*preparedImport, error) {
	out := &preparedImport{
		members:             make([]importMember, 0, len(payload.Members)),
		items:               make([]importItem, 0, len(payload.Items)),
		valuations:          make([]importValuation, 0, len(payload.Valuations)),
		cashFlows:           make([]importCashFlow, 0, len(payload.CashFlows)),
		cashflowItems:       make([]importCashflowItem, 0, len(payload.CashflowItems)),
		cashflowEntries:     make([]importCashflowEntry, 0, len(payload.CashflowEntries)),
		cashflowAutoRecords: make([]importCashflowAutoRecord, 0, len(payload.CashflowAutoRecords)),
		insurancePolicies:   make([]importInsurancePolicy, 0, len(payload.InsurancePolicies)),
		snapshots:           make([]importSnapshot, 0, len(payload.Snapshots)),
	}

	memberNames := make(map[uint64]string, len(payload.Members))
	for _, m := range payload.Members {
		if m.ID == 0 {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "成员 ID 不合法")
		}
		if _, exists := memberNames[m.ID]; exists {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "成员 ID 重复")
		}
		name := strings.TrimSpace(m.Name)
		if name == "" || len([]rune(name)) > MaxMemberNameLen {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "成员昵称需为 1~32 个字符")
		}
		if hit := containsDirectIdentifier(name); hit != "" {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "请使用昵称或角色（如「我」「配偶」），不要填写真实姓名或证件信息")
		}
		if m.SortOrder < 0 {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "成员排序号不合法")
		}
		memberNames[m.ID] = name
		out.members = append(out.members, importMember{
			oldID: m.ID, name: name, sortOrder: m.SortOrder, visible: m.Visible,
		})
	}

	for _, v := range payload.Items {
		// 旧导出中的手工投资理财条目不再保留，投资理财由收益页交易自动核算。
		if v.Category == domain.LedgerCategoryInvestment {
			continue
		}
		in := ItemInput{
			Name: v.Name, Category: v.Category, SubType: v.SubType,
			AmountCents: v.AmountCents, Currency: v.Currency, RiskType: v.RiskType,
			Note: v.Note,
		}
		if err := validateItem(&in); err != nil {
			return nil, err
		}
		memberName, err := prepareMemberSnapshot(v.MemberName, v.MemberID, memberNames)
		if err != nil {
			return nil, err
		}
		out.items = append(out.items, importItem{
			oldMemberID: v.MemberID, memberName: memberName, input: in,
		})
	}

	today := s.businessToday()
	for _, v := range payload.Valuations {
		date, err := prepareBusinessDate(v.ValueDate, today)
		if err != nil {
			return nil, err
		}
		if v.ValueCents <= 0 || v.ValueCents > MaxAmountCents {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "组合市值需大于 0 且不超过 1 亿元")
		}
		reason := strings.TrimSpace(v.Reason)
		if reason == "" {
			reason = domain.LedgerAdjustOtherReason
		}
		if !domain.LedgerAdjustReasonValid(reason) {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "校准原因不合法")
		}
		out.valuations = append(out.valuations, importValuation{date: date, cents: v.ValueCents, reason: reason})
	}

	for _, v := range payload.CashFlows {
		date, err := prepareBusinessDate(v.FlowDate, today)
		if err != nil {
			return nil, err
		}
		direction := strings.TrimSpace(v.Direction)
		if !domain.LedgerIsFlowDirection(direction) {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "请选择资金投入或资金转出")
		}
		if v.AmountCents <= 0 || v.AmountCents > MaxAmountCents {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "金额需大于 0 且不超过 1 亿元")
		}
		note := strings.TrimSpace(v.Note)
		if len([]rune(note)) > MaxReturnNoteLen {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "备注不超过 200 个字符")
		}
		if hit := containsDirectIdentifier(note); hit != "" {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
		}
		memberName, err := prepareMemberSnapshot(v.MemberName, v.MemberID, memberNames)
		if err != nil {
			return nil, err
		}
		out.cashFlows = append(out.cashFlows, importCashFlow{
			oldMemberID: v.MemberID, memberName: memberName,
			date: date, direction: direction, cents: v.AmountCents, note: note,
		})
	}

	cfItemsByID := make(map[uint64]CashflowItemInput, len(payload.CashflowItems))
	for _, v := range payload.CashflowItems {
		if v.ID == 0 {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "现金流预算项 ID 不合法")
		}
		if _, exists := cfItemsByID[v.ID]; exists {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "现金流预算项 ID 重复")
		}
		if v.SortOrder < 0 {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "现金流预算项排序号不合法")
		}
		in := CashflowItemInput{
			Year: v.Year, Direction: v.Direction, Kind: v.Kind, Name: v.Name,
			AmountCents: v.AmountCents, Frequency: v.Frequency,
			ExpenseType: v.ExpenseType, IsPassive: v.IsPassive,
		}
		in.Year = normalizeCashflowYearField(in.Year, s.now())
		if err := validateCashflowItem(&in); err != nil {
			return nil, err
		}
		cfItemsByID[v.ID] = in
		out.cashflowItems = append(out.cashflowItems, importCashflowItem{
			oldID: v.ID, sortOrder: v.SortOrder, input: in,
		})
	}

	for _, v := range payload.CashflowEntries {
		month := strings.TrimSpace(v.Month)
		if err := validateCashflowMonth(month, s.now()); err != nil {
			return nil, err
		}
		item, ok := cfItemsByID[v.ItemID]
		if !ok {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "现金流月度记录引用的预算项不存在")
		}
		if month[:4] != item.Year {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "记录月份与预算所属年度不一致")
		}
		direction := strings.TrimSpace(v.Direction)
		if direction != item.Direction {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "现金流记录方向与预算项不一致")
		}
		if v.AmountCents <= 0 || v.AmountCents > MaxAmountCents {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "金额需大于 0 且不超过 1 亿元")
		}
		note, err := normalizeCashflowNote(v.Note)
		if err != nil {
			return nil, err
		}
		out.cashflowEntries = append(out.cashflowEntries, importCashflowEntry{
			oldItemID: v.ItemID, direction: direction, month: month,
			cents: v.AmountCents, note: note,
		})
	}

	autoSeen := make(map[string]struct{}, len(payload.CashflowAutoRecords))
	for _, v := range payload.CashflowAutoRecords {
		item, ok := cfItemsByID[v.ItemID]
		if !ok {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "现金流自动生成标记引用的预算项不存在")
		}
		month := strings.TrimSpace(v.Month)
		if err := validateCashflowMonth(month, s.now()); err != nil {
			return nil, err
		}
		if month[:4] != item.Year {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "自动生成标记月份与预算所属年度不一致")
		}
		key := strconv.FormatUint(v.ItemID, 10) + "|" + month
		if _, exists := autoSeen[key]; exists {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "现金流自动生成标记重复")
		}
		autoSeen[key] = struct{}{}
		out.cashflowAutoRecords = append(out.cashflowAutoRecords, importCashflowAutoRecord{
			oldItemID: v.ItemID, month: month,
		})
	}

	for _, v := range payload.InsurancePolicies {
		in := InsurancePolicyInput{
			Name: v.Name, Company: v.Company,
			Category: v.Category, Frequency: v.Frequency,
			AmountCents: v.AmountCents, CoverageCents: v.CoverageCents,
		}
		if err := validateInsurancePolicy(&in); err != nil {
			return nil, err
		}
		insuredName, err := prepareMemberSnapshot(v.InsuredName, v.MemberID, memberNames)
		if err != nil {
			return nil, err
		}
		out.insurancePolicies = append(out.insurancePolicies, importInsurancePolicy{
			oldMemberID: v.MemberID, memberName: insuredName, input: in,
		})
	}

	currentPeriod := s.now().UTC().Format("2006-01")
	seenPeriod := map[string]bool{}
	for _, v := range payload.Snapshots {
		period := strings.TrimSpace(v.Period)
		if !snapshotPeriodRe.MatchString(period) {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "快照周期格式应为 YYYY-MM")
		}
		if period > currentPeriod {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "快照周期不能晚于当前月份")
		}
		if seenPeriod[period] {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "快照周期重复")
		}
		seenPeriod[period] = true
		sp := v.Payload
		if sp.TotalAssetCents < 0 || sp.TotalLiabilityCents < 0 || sp.NetAssetCents < 0 {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "快照金额不合法")
		}
		if sp.NetAssetCents != sp.TotalAssetCents-sp.TotalLiabilityCents {
			return nil, bizerr.New(bizerr.CodeInvalidArgument, "快照净资产与资产/负债不一致")
		}
		breakdown := make([]SnapshotBreakdown, 0, len(sp.Breakdown))
		for _, b := range sp.Breakdown {
			if !domain.LedgerSnapshotCategoryValid(b.Category) {
				return nil, bizerr.New(bizerr.CodeInvalidArgument, "快照明细分类不合法")
			}
			if b.AmountCents < 0 || b.Count < 0 {
				return nil, bizerr.New(bizerr.CodeInvalidArgument, "快照明细金额或数量不合法")
			}
			label := strings.TrimSpace(b.Label)
			if label == "" {
				label = domain.LedgerSnapshotCategoryLabel(b.Category)
			}
			breakdown = append(breakdown, SnapshotBreakdown{
				Category: b.Category, Label: label, AmountCents: b.AmountCents, Count: b.Count,
			})
		}
		out.snapshots = append(out.snapshots, importSnapshot{
			period: period,
			payload: SnapshotPayload{
				TotalAssetCents: sp.TotalAssetCents, TotalLiabilityCents: sp.TotalLiabilityCents,
				NetAssetCents: sp.NetAssetCents, Breakdown: breakdown,
			},
		})
	}
	if err := s.preparePortfolioImport(payload, memberNames, out); err != nil {
		return nil, err
	}
	return out, nil
}

// prepareMemberSnapshot 还原成员昵称快照：优先沿用导出条目里的历史快照，
// 缺省时取导出成员列表中的昵称；引用了已删除成员且无快照时返回空串。
func prepareMemberSnapshot(raw string, oldID *uint64, memberNames map[uint64]string) (string, error) {
	if oldID == nil {
		return "", nil
	}
	name := strings.TrimSpace(raw)
	if name == "" {
		name = memberNames[*oldID]
	}
	if name == "" {
		return "", nil
	}
	if len([]rune(name)) > MaxMemberNameLen {
		return "", bizerr.New(bizerr.CodeInvalidArgument, "成员昵称需为 1~32 个字符")
	}
	if hit := containsDirectIdentifier(name); hit != "" {
		return "", bizerr.New(bizerr.CodeInvalidArgument, "请使用昵称或角色（如「我」「配偶」），不要填写真实姓名或证件信息")
	}
	return name, nil
}

// prepareBusinessDate 导入记录日期不允许留空（避免空值被静默替换为今天）。
func prepareBusinessDate(raw, today string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", bizerr.New(bizerr.CodeInvalidArgument, "业务日期不能为空")
	}
	return normalizeBusinessDate(raw, today)
}

// checkImportLimits 校验数量上限：覆盖模式只校验文件，追加模式叠加现有数量。
func (s *Service) checkImportLimits(ctx context.Context, tx *repository.Repository, owner, mode string, p *preparedImport) error {
	var existingMembers, existingItems, existingValuations, existingCashFlows, existingPolicies, existingTrades int64
	existingAssetSymbols := map[string]bool{}
	if mode == ImportModeMerge {
		var err error
		if existingMembers, err = tx.CountMembers(ctx, owner); err != nil {
			return err
		}
		if existingItems, err = tx.CountItems(ctx, owner); err != nil {
			return err
		}
		if existingValuations, err = tx.CountValuations(ctx, owner); err != nil {
			return err
		}
		if existingCashFlows, err = tx.CountCashFlows(ctx, owner); err != nil {
			return err
		}
		if existingPolicies, err = tx.CountInsurancePolicies(ctx, owner); err != nil {
			return err
		}
		if existingTrades, err = tx.CountTrades(ctx, owner); err != nil {
			return err
		}
		existingAssets, err := tx.ListAssets(ctx, owner, true)
		if err != nil {
			return err
		}
		for _, row := range existingAssets {
			existingAssetSymbols[row.Symbol] = true
		}
	}
	if existingMembers+int64(len(p.members)) > MaxMembers {
		return bizerr.New(bizerr.CodeInvalidArgument, "成员数量已达上限")
	}
	if existingItems+int64(len(p.items)) > int64(s.opts.MaxItems) {
		return bizerr.New(bizerr.CodeInvalidArgument, "条目数量已达上限，请先归档或删除历史记录")
	}
	if existingValuations+int64(len(p.valuations)) > int64(s.opts.MaxReturnRecords) {
		return bizerr.New(bizerr.CodeInvalidArgument, "校准记录数量已达上限，请先清理历史记录")
	}
	if existingCashFlows+int64(len(p.cashFlows)) > int64(s.opts.MaxReturnRecords) {
		return bizerr.New(bizerr.CodeInvalidArgument, "资金流水数量已达上限，请先清理历史记录")
	}
	if existingPolicies+int64(len(p.insurancePolicies)) > MaxInsurancePolicies {
		return bizerr.New(bizerr.CodeInvalidArgument, "保单数量已达上限，请先删除不用的保单")
	}
	newAssets := 0
	for _, asset := range p.portfolioAssets {
		if mode == ImportModeMerge && existingAssetSymbols[asset.symbol] {
			continue
		}
		newAssets++
	}
	if newAssets > MaxAssets {
		return bizerr.New(bizerr.CodeInvalidArgument, "资产数量已达上限，请先归档不再持有的标的")
	}
	if existingTrades+int64(len(p.trades)) > int64(s.opts.MaxReturnRecords) {
		return bizerr.New(bizerr.CodeInvalidArgument, "交易记录数量已达上限，请先清理历史记录")
	}
	yearCounts := map[string]int{}
	for _, item := range p.cashflowItems {
		yearCounts[item.input.Year]++
	}
	for year, count := range yearCounts {
		existing := int64(0)
		if mode == ImportModeMerge {
			var err error
			if existing, err = tx.CountCashflowItemsByYear(ctx, owner, year); err != nil {
				return err
			}
		}
		if existing+int64(count) > MaxCashflowItems {
			return bizerr.New(bizerr.CodeInvalidArgument, "该年度预算项数量已达上限，请先删除不用的项目")
		}
	}
	return nil
}

// writeImported 以当前用户 DEK 重新加密并写入全部导入数据。
func (s *Service) writeImported(
	ctx context.Context,
	tx *repository.Repository,
	owner, traceID string,
	p *preparedImport,
	result *ImportResult,
) error {
	dek, keyVersion, err := s.dekFor(ctx, tx, owner)
	if err != nil {
		return err
	}
	now := s.nowUTC()

	memberIDs := make(map[uint64]uint64, len(p.members))
	for _, m := range p.members {
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		row := &domain.LedgerMember{
			OwnerRef: owner, RowUID: rowUID, SortOrder: m.sortOrder, Hidden: !m.visible,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		if row.NameCipher, err = s.keys.Seal(dek, []byte(m.name), security.BuildAAD(owner, rowUID, "name")); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.memberRow(row).Canonical())
		if err := tx.CreateMember(ctx, row); err != nil {
			return err
		}
		memberIDs[m.oldID] = row.ID
		result.Members++
	}

	for _, it := range p.items {
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		in := it.input
		if it.oldMemberID != nil {
			if id, ok := memberIDs[*it.oldMemberID]; ok {
				in.MemberID = &id
			}
		}
		row := &domain.LedgerItem{
			OwnerRef: owner, RowUID: rowUID, Category: in.Category,
			Currency: in.Currency, RiskType: in.RiskType, MemberID: in.MemberID,
			KeyVersion: keyVersion, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.fillCiphers(row, dek, in, it.memberName); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.itemRow(row).Canonical())
		if err := tx.CreateItem(ctx, row); err != nil {
			return err
		}
		result.Items++
	}

	for _, v := range p.valuations {
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		sealed, err := s.keys.Seal(dek, []byte(strconv.FormatInt(v.cents, 10)),
			security.BuildAAD(owner, rowUID, "value"))
		if err != nil {
			return err
		}
		row := &domain.LedgerValuation{
			OwnerRef: owner, RowUID: rowUID, ValueDate: v.date, Reason: v.reason,
			ValueCipher: sealed, KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.valuationRow(row).Canonical())
		if err := tx.UpsertValuation(ctx, row); err != nil {
			return err
		}
		result.Valuations++
	}

	for _, cf := range p.cashFlows {
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		amountCipher, err := s.sealInt(dek, owner, rowUID, "amount", cf.cents)
		if err != nil {
			return err
		}
		noteCipher, err := s.sealText(dek, owner, rowUID, "note", cf.note)
		if err != nil {
			return err
		}
		memberCipher, err := s.sealText(dek, owner, rowUID, "member_name", cf.memberName)
		if err != nil {
			return err
		}
		var memberID *uint64
		if cf.oldMemberID != nil {
			if id, ok := memberIDs[*cf.oldMemberID]; ok {
				memberID = &id
			}
		}
		row := &domain.LedgerCashFlow{
			OwnerRef: owner, RowUID: rowUID, FlowDate: cf.date, Direction: cf.direction,
			AmountCipher: amountCipher, NoteCipher: noteCipher,
			MemberID: memberID, MemberCipher: memberCipher,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.cashFlowRow(row).Canonical())
		if err := tx.CreateCashFlow(ctx, row); err != nil {
			return err
		}
		result.CashFlows++
	}

	cashflowItemIDs := make(map[uint64]uint64, len(p.cashflowItems))
	for _, item := range p.cashflowItems {
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		in := item.input
		row := &domain.LedgerCashflowItem{
			OwnerRef: owner, RowUID: rowUID, Year: in.Year,
			Direction: in.Direction, Kind: in.Kind, Frequency: in.Frequency,
			ExpenseType: in.ExpenseType, IsPassive: in.IsPassive, SortOrder: item.sortOrder,
			KeyVersion: keyVersion, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.fillCashflowItemCiphers(row, dek, in); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.cashflowItemRow(row).Canonical())
		if err := tx.CreateCashflowItem(ctx, row); err != nil {
			return err
		}
		cashflowItemIDs[item.oldID] = row.ID
		result.CashflowItems++
	}

	for _, entry := range p.cashflowEntries {
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		row := &domain.LedgerCashflowEntry{
			OwnerRef: owner, RowUID: rowUID, ItemID: cashflowItemIDs[entry.oldItemID],
			Direction: entry.direction, Month: entry.month,
			KeyVersion: keyVersion, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.fillCashflowEntryCiphers(row, dek, entry.cents, entry.note); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.cashflowEntryRow(row).Canonical())
		if err := tx.CreateCashflowEntry(ctx, row); err != nil {
			return err
		}
		result.CashflowEntries++
	}

	for _, mark := range p.cashflowAutoRecords {
		itemID, ok := cashflowItemIDs[mark.oldItemID]
		if !ok {
			continue
		}
		if err := tx.CreateCashflowAutoRecord(ctx, &domain.LedgerCashflowAutoRecord{
			OwnerRef: owner, ItemID: itemID, Month: mark.month, CreatedAt: now,
		}); err != nil {
			return err
		}
		result.CashflowAutoRecords++
	}

	for _, policy := range p.insurancePolicies {
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		in := policy.input
		in.MemberID = nil
		if policy.oldMemberID != nil {
			if id, ok := memberIDs[*policy.oldMemberID]; ok {
				in.MemberID = &id
			}
		}
		row := &domain.LedgerInsurancePolicy{
			OwnerRef: owner, RowUID: rowUID, MemberID: in.MemberID,
			Category: in.Category, Frequency: in.Frequency,
			KeyVersion: keyVersion, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		if err := s.fillInsurancePolicyCiphers(row, dek, in, policy.memberName); err != nil {
			return err
		}
		row.RowMAC = s.keys.RowMAC(s.insurancePolicyRow(row).Canonical())
		if err := tx.CreateInsurancePolicy(ctx, row); err != nil {
			return err
		}
		result.InsurancePolicies++
	}

	if err := s.writeImportedPortfolio(ctx, tx, owner, dek, keyVersion, now, memberIDs, p, result); err != nil {
		return err
	}

	for _, snap := range p.snapshots {
		raw, err := json.Marshal(snap.payload)
		if err != nil {
			return err
		}
		sealed, err := s.keys.Seal(dek, raw, security.BuildAAD(owner, snap.period, "snapshot"))
		if err != nil {
			return err
		}
		if err := tx.UpsertSnapshot(ctx, &domain.LedgerSnapshot{
			OwnerRef: owner, Period: snap.period, PayloadCipher: sealed,
			KeyVersion: keyVersion, UpdatedAt: now,
		}); err != nil {
			return err
		}
		result.Snapshots++
	}

	// 当月快照始终以导入后的条目重算，避免文件中的旧快照与条目不一致。
	if err := s.recomputeSnapshot(ctx, tx, owner, dek, keyVersion); err != nil {
		return err
	}
	if err := tx.AppendAudit(ctx, owner, "privacy.import", "owner", owner[:8], traceID); err != nil {
		return err
	}
	return nil
}
