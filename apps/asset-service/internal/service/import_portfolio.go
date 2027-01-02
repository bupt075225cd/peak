package service

import (
	"context"
	"strings"
	"time"

	"peak/apps/asset-service/internal/repository"
	"peak/libs/domain"
	bizerr "peak/libs/errors"
	"peak/libs/security"
)

type (
	importAsset struct {
		oldID    uint64
		symbol   string
		alias    string
		kind     string
		market   string
		currency string
		archived bool
	}
	importTrade struct {
		oldAssetID   uint64
		assetSymbol  string
		tradeDate    string
		direction    string
		status       string
		riskType     string
		sharesScaled int64
		priceScaled  int64
		feeCents     int64
		amountCents  int64
		note         string
		oldMemberID  *uint64
		memberName   string
	}
	importCashAccount struct {
		currency     string
		openingDate  string
		openingCents int64
	}
	importCashAdjustment struct {
		symbol      string
		kind        string
		adjustDate  string
		amountCents int64
		note        string
		oldMemberID *uint64
		memberName  string
	}
	importShareAdjustment struct {
		symbol     string
		kind       string
		adjustDate string
		ratioFrom  int64
		ratioTo    int64
		note       string
	}
)

// preparePortfolioImport 校验并归一化投资组合导出数据；不访问数据库。
func (s *Service) preparePortfolioImport(
	payload *ExportPayload,
	memberNames map[uint64]string,
	out *preparedImport,
) error {
	assetIDs := make(map[uint64]string, len(payload.PortfolioAssets))
	assetKinds := make(map[string]string, len(payload.PortfolioAssets))
	out.portfolioAssets = make([]importAsset, 0, len(payload.PortfolioAssets))
	for _, v := range payload.PortfolioAssets {
		if v.ID == 0 {
			return bizerr.New(bizerr.CodeInvalidArgument, "资产 ID 不合法")
		}
		if _, exists := assetIDs[v.ID]; exists {
			return bizerr.New(bizerr.CodeInvalidArgument, "资产 ID 重复")
		}
		symbol := strings.ToUpper(strings.TrimSpace(v.Symbol))
		if !symbolPattern.MatchString(symbol) {
			return bizerr.New(bizerr.CodeInvalidArgument, "资产代码格式不正确")
		}
		if _, exists := assetKinds[symbol]; exists {
			return bizerr.New(bizerr.CodeInvalidArgument, "资产代码重复")
		}
		kind := strings.TrimSpace(v.Kind)
		if !domain.LedgerAssetKindValid(kind) {
			return bizerr.New(bizerr.CodeInvalidArgument, "资产类别不合法")
		}
		currency := strings.TrimSpace(v.Currency)
		if currency == "" {
			currency = domain.LedgerCurrencyCNY
		}
		if !isCurrency(currency) {
			return bizerr.New(bizerr.CodeInvalidArgument, "币种不合法")
		}
		alias := strings.TrimSpace(v.Alias)
		if alias == "" {
			alias = symbol
		}
		if len([]rune(alias)) > MaxNameLen {
			return bizerr.New(bizerr.CodeInvalidArgument, "名称不超过 64 个字符")
		}
		if hit := containsDirectIdentifier(alias); hit != "" {
			return bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
		}
		out.portfolioAssets = append(out.portfolioAssets, importAsset{
			oldID: v.ID, symbol: symbol, alias: alias, kind: kind,
			market: strings.TrimSpace(v.Market), currency: currency, archived: v.Archived,
		})
		assetIDs[v.ID] = symbol
		assetKinds[symbol] = kind
	}

	today := s.businessToday()
	out.trades = make([]importTrade, 0, len(payload.Trades))
	for _, v := range payload.Trades {
		symbol := strings.ToUpper(strings.TrimSpace(v.Symbol))
		if v.AssetID != 0 {
			mapped, ok := assetIDs[v.AssetID]
			if !ok {
				return bizerr.New(bizerr.CodeInvalidArgument, "交易引用的资产不存在")
			}
			if symbol != "" && symbol != mapped {
				return bizerr.New(bizerr.CodeInvalidArgument, "交易资产代码与资产不一致")
			}
			symbol = mapped
		} else if symbol == "" {
			return bizerr.New(bizerr.CodeInvalidArgument, "交易缺少资产")
		}
		kind, ok := assetKinds[symbol]
		if !ok {
			return bizerr.New(bizerr.CodeInvalidArgument, "交易引用的资产不存在")
		}
		date, err := prepareBusinessDate(v.TradeDate, today)
		if err != nil {
			return err
		}
		direction := strings.TrimSpace(v.Direction)
		if !domain.LedgerTradeDirectionValid(direction) {
			return bizerr.New(bizerr.CodeInvalidArgument, "请选择买入或卖出")
		}
		if v.SharesScaled <= 0 || v.SharesScaled > MaxSharesScaled {
			return bizerr.New(bizerr.CodeInvalidArgument, "数量需大于 0 且不超过上限")
		}
		if step := sharesStep(kind); v.SharesScaled%step != 0 {
			return bizerr.New(bizerr.CodeInvalidArgument, "数量精度超出该资产类别的限制")
		}
		if v.FeeCents < 0 || v.FeeCents > MaxAmountCents {
			return bizerr.New(bizerr.CodeInvalidArgument, "费用不能为负数且不超过 1 亿元")
		}
		note := strings.TrimSpace(v.Note)
		if len([]rune(note)) > MaxReturnNoteLen {
			return bizerr.New(bizerr.CodeInvalidArgument, "备注不超过 200 个字符")
		}
		if hit := containsDirectIdentifier(note); hit != "" {
			return bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
		}
		riskType, err := parseTradeRisk(v.RiskType)
		if err != nil {
			return err
		}
		status := strings.TrimSpace(v.Status)
		price := v.PriceScaled
		amount := v.AmountCents
		switch status {
		case domain.LedgerTradePendingNAV:
			if kind != domain.LedgerAssetFundOTC {
				return bizerr.New(bizerr.CodeInvalidArgument, "只有场外基金支持按当日净值成交")
			}
			if price != 0 || amount != 0 || v.FeeCents != 0 {
				return bizerr.New(bizerr.CodeInvalidArgument, "未知价申购交易的价格、金额与费用应为 0")
			}
		case domain.LedgerTradeConfirmed:
			if price <= 0 || price > MaxPriceScaled {
				return bizerr.New(bizerr.CodeInvalidArgument, "价格需大于 0 且不超过上限")
			}
			expected := tradeAmountCents(v.SharesScaled, price)
			if amount != expected {
				return bizerr.New(bizerr.CodeInvalidArgument, "交易金额与数量、价格不一致")
			}
		default:
			return bizerr.New(bizerr.CodeInvalidArgument, "交易状态不合法")
		}
		memberName, err := prepareMemberSnapshot(v.MemberName, v.MemberID, memberNames)
		if err != nil {
			return err
		}
		out.trades = append(out.trades, importTrade{
			oldAssetID: v.AssetID, assetSymbol: symbol, tradeDate: date,
			direction: direction, status: status, riskType: riskType, sharesScaled: v.SharesScaled,
			priceScaled: price, feeCents: v.FeeCents, amountCents: amount,
			note: note, oldMemberID: v.MemberID, memberName: memberName,
		})
	}

	seenCurrency := make(map[string]bool, len(payload.CashAccounts))
	out.cashAccounts = make([]importCashAccount, 0, len(payload.CashAccounts))
	for _, v := range payload.CashAccounts {
		currency := strings.TrimSpace(v.Currency)
		if currency == "" {
			currency = domain.LedgerCurrencyCNY
		}
		if !isCurrency(currency) {
			return bizerr.New(bizerr.CodeInvalidArgument, "币种不合法")
		}
		if seenCurrency[currency] {
			return bizerr.New(bizerr.CodeInvalidArgument, "现金账户币种重复")
		}
		seenCurrency[currency] = true
		date, err := prepareBusinessDate(v.OpeningDate, today)
		if err != nil {
			return err
		}
		if v.OpeningCents < 0 || v.OpeningCents > MaxAmountCents {
			return bizerr.New(bizerr.CodeInvalidArgument, "期初金额需在 0 ~ 1 亿元之间")
		}
		out.cashAccounts = append(out.cashAccounts, importCashAccount{
			currency: currency, openingDate: date, openingCents: v.OpeningCents,
		})
	}

	out.cashAdjustments = make([]importCashAdjustment, 0, len(payload.CashAdjustments))
	for _, v := range payload.CashAdjustments {
		symbol := strings.ToUpper(strings.TrimSpace(v.Symbol))
		if symbol != "" {
			if _, ok := assetKinds[symbol]; !ok {
				return bizerr.New(bizerr.CodeInvalidArgument, "资产不在库中，请先添加")
			}
		}
		kind := strings.TrimSpace(v.Kind)
		if !domain.LedgerCashAdjustKindValid(kind) {
			return bizerr.New(bizerr.CodeInvalidArgument, "调整类型不合法")
		}
		date, err := prepareBusinessDate(v.AdjustDate, today)
		if err != nil {
			return err
		}
		if v.AmountCents <= 0 || v.AmountCents > MaxAmountCents {
			return bizerr.New(bizerr.CodeInvalidArgument, "金额需大于 0 且不超过 1 亿元")
		}
		note := strings.TrimSpace(v.Note)
		if len([]rune(note)) > MaxReturnNoteLen {
			return bizerr.New(bizerr.CodeInvalidArgument, "备注不超过 200 个字符")
		}
		if hit := containsDirectIdentifier(note); hit != "" {
			return bizerr.New(bizerr.CodeInvalidArgument, "请勿填写身份证号、银行卡号或手机号等直接标识信息（"+hit+"）")
		}
		memberName, err := prepareMemberSnapshot(v.MemberName, v.MemberID, memberNames)
		if err != nil {
			return err
		}
		out.cashAdjustments = append(out.cashAdjustments, importCashAdjustment{
			symbol: symbol, kind: kind, adjustDate: date, amountCents: v.AmountCents,
			note: note, oldMemberID: v.MemberID, memberName: memberName,
		})
	}

	out.shareAdjustments = make([]importShareAdjustment, 0, len(payload.ShareAdjustments))
	for _, v := range payload.ShareAdjustments {
		symbol := strings.ToUpper(strings.TrimSpace(v.Symbol))
		if symbol == "" {
			return bizerr.New(bizerr.CodeInvalidArgument, "份额调整缺少资产")
		}
		if _, ok := assetKinds[symbol]; !ok {
			return bizerr.New(bizerr.CodeInvalidArgument, "资产不在库中，请先添加")
		}
		kind := strings.TrimSpace(v.Kind)
		if err := validateShareAdjustRatio(kind, v.RatioFrom, v.RatioTo); err != nil {
			return err
		}
		date, err := prepareBusinessDate(v.AdjustDate, today)
		if err != nil {
			return err
		}
		note, err := normalizeShareAdjustNote(v.Note)
		if err != nil {
			return err
		}
		out.shareAdjustments = append(out.shareAdjustments, importShareAdjustment{
			symbol: symbol, kind: kind, adjustDate: date,
			ratioFrom: v.RatioFrom, ratioTo: v.RatioTo, note: note,
		})
	}
	return nil
}

// writeImportedPortfolio 以当前用户 DEK 与行 MAC 重新写入投资组合数据。
func (s *Service) writeImportedPortfolio(
	ctx context.Context,
	tx *repository.Repository,
	owner string,
	dek []byte,
	keyVersion int,
	now time.Time,
	memberIDs map[uint64]uint64,
	p *preparedImport,
	result *ImportResult,
) error {
	assetIDsByOld := make(map[uint64]uint64, len(p.portfolioAssets))
	assetIDsBySymbol := make(map[string]uint64, len(p.portfolioAssets))
	existingAssetIDs := make(map[string]uint64)
	if result.Mode == ImportModeMerge {
		rows, err := tx.ListAssets(ctx, owner, true)
		if err != nil {
			return err
		}
		for _, row := range rows {
			existingAssetIDs[strings.ToUpper(row.Symbol)] = row.ID
		}
	}
	for _, a := range p.portfolioAssets {
		if id, ok := existingAssetIDs[a.symbol]; ok {
			assetIDsByOld[a.oldID] = id
			assetIDsBySymbol[a.symbol] = id
			continue
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		aliasCipher, err := s.sealText(dek, owner, rowUID, "alias", a.alias)
		if err != nil {
			return err
		}
		row := &domain.LedgerPortfolioAsset{
			OwnerRef: owner, RowUID: rowUID, Symbol: a.symbol, AliasCipher: aliasCipher,
			Kind: a.kind, Market: a.market, Currency: a.currency, Archived: a.archived,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.assetRow(row).Canonical())
		if err := tx.CreateAsset(ctx, row); err != nil {
			return err
		}
		assetIDsByOld[a.oldID] = row.ID
		assetIDsBySymbol[a.symbol] = row.ID
		existingAssetIDs[a.symbol] = row.ID
		result.PortfolioAssets++
	}

	for _, t := range p.trades {
		assetID := assetIDsByOld[t.oldAssetID]
		if assetID == 0 {
			assetID = assetIDsBySymbol[t.assetSymbol]
		}
		if assetID == 0 {
			return bizerr.New(bizerr.CodeInvalidArgument, "交易引用的资产不存在")
		}
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		sharesCipher, err := s.sealInt(dek, owner, rowUID, "shares", t.sharesScaled)
		if err != nil {
			return err
		}
		priceCipher, err := s.sealInt(dek, owner, rowUID, "price", t.priceScaled)
		if err != nil {
			return err
		}
		feeCipher, err := s.sealInt(dek, owner, rowUID, "fee", t.feeCents)
		if err != nil {
			return err
		}
		amountCipher, err := s.sealInt(dek, owner, rowUID, "amount", t.amountCents)
		if err != nil {
			return err
		}
		noteCipher, err := s.sealText(dek, owner, rowUID, "note", t.note)
		if err != nil {
			return err
		}
		memberCipher, err := s.sealText(dek, owner, rowUID, "member_name", t.memberName)
		if err != nil {
			return err
		}
		var memberID *uint64
		if t.oldMemberID != nil {
			if id, ok := memberIDs[*t.oldMemberID]; ok {
				memberID = &id
			}
		}
		row := &domain.LedgerTrade{
			OwnerRef: owner, RowUID: rowUID, AssetID: assetID, Symbol: t.assetSymbol,
			TradeDate: t.tradeDate, Direction: t.direction, Status: t.status,
			RiskType: normalizedTradeRisk(t.riskType),
			SharesCipher: sharesCipher, PriceCipher: priceCipher,
			FeeCipher: feeCipher, AmountCipher: amountCipher, NoteCipher: noteCipher,
			MemberID: memberID, MemberCipher: memberCipher,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.tradeRow(row).Canonical())
		if err := tx.CreateTrade(ctx, row); err != nil {
			return err
		}
		result.Trades++
	}

	for _, a := range p.cashAccounts {
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		openingCipher, err := s.sealInt(dek, owner, rowUID, "opening", a.openingCents)
		if err != nil {
			return err
		}
		row := &domain.LedgerCashAccount{
			OwnerRef: owner, RowUID: rowUID, Currency: a.currency,
			OpeningDate: a.openingDate, OpeningCipher: openingCipher,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		mac := security.CashAccountRow{
			OwnerRef: owner, RowUID: rowUID, Currency: a.currency,
			OpeningDate: a.openingDate, KeyVersion: keyVersion,
			UpdatedAt: now, OpeningCipher: openingCipher,
		}
		row.RowMAC = s.keys.RowMAC(mac.Canonical())
		if err := tx.UpsertCashAccount(ctx, row); err != nil {
			return err
		}
		result.CashAccounts++
	}

	for _, a := range p.cashAdjustments {
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		amountCipher, err := s.sealInt(dek, owner, rowUID, "amount", a.amountCents)
		if err != nil {
			return err
		}
		noteCipher, err := s.sealText(dek, owner, rowUID, "note", a.note)
		if err != nil {
			return err
		}
		memberCipher, err := s.sealText(dek, owner, rowUID, "member_name", a.memberName)
		if err != nil {
			return err
		}
		var memberID *uint64
		if a.oldMemberID != nil {
			if id, ok := memberIDs[*a.oldMemberID]; ok {
				memberID = &id
			}
		}
		row := &domain.LedgerCashAdjustment{
			OwnerRef: owner, RowUID: rowUID, Symbol: a.symbol, Kind: a.kind,
			AdjustDate: a.adjustDate, AmountCipher: amountCipher, NoteCipher: noteCipher,
			MemberID: memberID, MemberCipher: memberCipher,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.cashAdjustRow(row).Canonical())
		if err := tx.CreateCashAdjustment(ctx, row); err != nil {
			return err
		}
		result.CashAdjustments++
	}

	for _, a := range p.shareAdjustments {
		rowUID, err := security.NewRowUID()
		if err != nil {
			return err
		}
		fromCipher, err := s.sealInt(dek, owner, rowUID, "ratio_from", a.ratioFrom)
		if err != nil {
			return err
		}
		toCipher, err := s.sealInt(dek, owner, rowUID, "ratio_to", a.ratioTo)
		if err != nil {
			return err
		}
		noteCipher, err := s.sealText(dek, owner, rowUID, "note", a.note)
		if err != nil {
			return err
		}
		row := &domain.LedgerShareAdjustment{
			OwnerRef: owner, RowUID: rowUID, Symbol: a.symbol, Kind: a.kind,
			AdjustDate: a.adjustDate, RatioFromCipher: fromCipher,
			RatioToCipher: toCipher, NoteCipher: noteCipher,
			KeyVersion: keyVersion, CreatedAt: now, UpdatedAt: now,
		}
		row.RowMAC = s.keys.RowMAC(s.shareAdjustRow(row).Canonical())
		if err := tx.CreateShareAdjustment(ctx, row); err != nil {
			return err
		}
		result.ShareAdjustments++
	}
	return nil
}
