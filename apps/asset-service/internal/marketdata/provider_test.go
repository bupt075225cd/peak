package marketdata

import (
	"testing"
	"time"
)

func TestSetHolidaysAndIsTradingDay(t *testing.T) {
	t.Cleanup(func() { _ = SetHolidays(nil) })
	if err := SetHolidays([]string{"2026-10-01", " 2026-10-02 "}); err != nil {
		t.Fatalf("set holidays: %v", err)
	}
	closed := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	if IsTradingDay(closed) {
		t.Fatal("configured holiday must not be a trading day")
	}
	if days := TradingDays(closed, closed.AddDate(0, 0, 1)); len(days) != 0 {
		t.Fatalf("trading days on holidays = %d, want 0", len(days))
	}
	// 10/1 周四、10/2 周五休市，10/3-4 周末，10/5-6 恢复交易。
	if days := TradingDays(closed, closed.AddDate(0, 0, 5)); len(days) != 2 {
		t.Fatalf("trading days after holidays = %d, want 2", len(days))
	}
	weekday := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	if !IsTradingDay(weekday) {
		t.Fatal("ordinary weekday should remain a trading day")
	}
	weekend := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)
	if IsTradingDay(weekend) {
		t.Fatal("weekend must not be a trading day")
	}
	if err := SetHolidays([]string{"2026/10/01"}); err == nil {
		t.Fatal("invalid holiday format should error")
	}
	// 非法输入不改写已有日历。
	if IsTradingDay(closed) {
		t.Fatal("failed SetHolidays must keep previous calendar")
	}
}
