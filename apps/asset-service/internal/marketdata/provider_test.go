package marketdata

import (
	"testing"
	"time"
)

func TestTradingCalendarDefaultsAndConfiguredHolidays(t *testing.T) {
	t.Cleanup(func() { _ = SetHolidays(nil) })

	// 内置 A 股休市日历：元旦、春节、国庆等休市，节后首个交易日正常。
	for _, date := range []string{"2023-01-02", "2024-01-01", "2024-02-09", "2026-02-16", "2026-10-01", "2026-10-05", "2027-01-01"} {
		at, err := time.Parse(DateLayout, date)
		if err != nil {
			t.Fatalf("parse %s: %v", date, err)
		}
		if IsTradingDay(at) {
			t.Fatalf("%s should be closed by built-in calendar", date)
		}
	}
	reopen := time.Date(2026, 10, 8, 0, 0, 0, 0, time.UTC)
	if !IsTradingDay(reopen) {
		t.Fatal("2026-10-08 should be a trading day")
	}

	// marketdata.holidays 追加临时休市：2030-06-03/04 为周一/周二。
	if err := SetHolidays([]string{"2030-06-03", " 2030-06-04 "}); err != nil {
		t.Fatalf("set holidays: %v", err)
	}
	closed := time.Date(2030, 6, 3, 0, 0, 0, 0, time.UTC)
	if IsTradingDay(closed) {
		t.Fatal("configured holiday must not be a trading day")
	}
	if days := TradingDays(closed, closed.AddDate(0, 0, 1)); len(days) != 0 {
		t.Fatalf("trading days on holidays = %d, want 0", len(days))
	}
	// 6/3-4 休市，6/5-7 恢复交易。
	if days := TradingDays(closed, closed.AddDate(0, 0, 4)); len(days) != 3 {
		t.Fatalf("trading days after holidays = %d, want 3", len(days))
	}
	weekday := time.Date(2030, 6, 7, 0, 0, 0, 0, time.UTC)
	if !IsTradingDay(weekday) {
		t.Fatal("ordinary weekday should remain a trading day")
	}
	weekend := time.Date(2030, 6, 8, 0, 0, 0, 0, time.UTC)
	if IsTradingDay(weekend) {
		t.Fatal("weekend must not be a trading day")
	}
	if err := SetHolidays([]string{"2030/06/03"}); err == nil {
		t.Fatal("invalid holiday format should error")
	}
	// 非法输入不改写已有追加日历。
	if IsTradingDay(closed) {
		t.Fatal("failed SetHolidays must keep previous calendar")
	}

	// 清空追加项后，追加休市恢复交易，但内置休市日历仍生效。
	if err := SetHolidays(nil); err != nil {
		t.Fatalf("clear holidays: %v", err)
	}
	if !IsTradingDay(closed) {
		t.Fatal("cleared configured holiday should be a trading day again")
	}
	if IsTradingDay(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("built-in holiday must remain closed after clearing configured holidays")
	}
}
