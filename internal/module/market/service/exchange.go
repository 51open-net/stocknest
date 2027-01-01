package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/pkg/db"
)

var exchangeCode = regexp.MustCompile("^[A-Z][A-Z0-9]{1,11}$")

// ListExchanges returns the configured markets in code order.
func (s *Service) ListExchanges(ctx context.Context, req *model.ListExchangesRequest) ([]*model.Exchange, int, error) {
	opts := []db.Option{db.WithOrder("code", nil)}
	opts = append(opts, listPaging(req.Page, req.PageSize)...)
	rows, err := s.exchanges.Find(ctx, nil, opts...)
	if err != nil {
		return nil, 0, logging.Error(ctx, s.log(ctx), "list exchanges failed", err)
	}
	total := 0
	if req.Count {
		count, err := s.exchanges.Count(ctx, nil)
		if err != nil {
			return nil, 0, logging.Error(ctx, s.log(ctx), "count exchanges failed", err)
		}
		total = int(count)
	}
	return rows, total, nil
}

func (s *Service) AddExchange(ctx context.Context, e model.Exchange) (*model.Exchange, error) {
	sourcesConfigured := strings.TrimSpace(e.PrimarySource) != "" || len(e.BackupSources) > 0
	e.Code = strings.ToUpper(strings.TrimSpace(e.Code))
	e.Name = strings.TrimSpace(e.Name)
	e.TimeZone = strings.TrimSpace(e.TimeZone)
	if !exchangeCode.MatchString(e.Code) || e.Name == "" || utf8.RuneCountInString(e.Name) > 64 || e.TimeZone == "" || e.TimeZone == "Local" || len(e.TimeZone) > 64 {
		return nil, market.ErrExchange
	}
	if _, err := time.LoadLocation(e.TimeZone); err != nil {
		return nil, market.ErrExchange
	}
	if _, err := parseSessions(e.Sessions); err != nil {
		return nil, market.ErrTradingHours
	}
	var err error
	e.PrimarySource, e.BackupSources, err = s.normalizeSources(e.PrimarySource, e.BackupSources)
	if err != nil {
		return nil, err
	}
	e.SourcesConfigured = sourcesConfigured
	existing, err := s.exchanges.Find(ctx, &model.ExchangeFilter{Code: db.Eq(e.Code)})
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "check exchange failed", err, "code", e.Code)
	}
	if len(existing) > 0 {
		return nil, market.ErrExchangeExists
	}
	if err := s.exchanges.Create(ctx, &e); err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "create exchange failed", err, "code", e.Code)
	}
	return &e, nil
}

func (s *Service) SetTradingHours(ctx context.Context, code string, sessions []model.TradingSession) (*model.Exchange, error) {
	if _, err := parseSessions(sessions); err != nil {
		return nil, market.ErrTradingHours
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if !exchangeCode.MatchString(code) {
		return nil, market.ErrExchange
	}
	e, err := s.exchanges.FindOne(ctx, &model.ExchangeFilter{Code: db.Eq(code)})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, market.ErrExchange
	}
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "find exchange failed", err, "code", code)
	}
	return s.saveExchangeSettings(ctx, e, sessions, e.PrimarySource, e.BackupSources)
}

// SetExchangeSettings updates an exchange's trading hours and provider order
// in one write, so a market cannot be left with half of a settings change.
func (s *Service) SetExchangeSettings(ctx context.Context, code string, sessions []model.TradingSession, primarySource string, backupSources []string) (*model.Exchange, error) {
	if _, err := parseSessions(sessions); err != nil {
		return nil, market.ErrTradingHours
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if !exchangeCode.MatchString(code) {
		return nil, market.ErrExchange
	}
	e, err := s.exchanges.FindOne(ctx, &model.ExchangeFilter{Code: db.Eq(code)})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, market.ErrExchange
	}
	if err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "find exchange failed", err, "code", code)
	}
	e.SourcesConfigured = true
	return s.saveExchangeSettings(ctx, e, sessions, primarySource, backupSources)
}

func (s *Service) saveExchangeSettings(ctx context.Context, e *model.Exchange, sessions []model.TradingSession, primarySource string, backupSources []string) (*model.Exchange, error) {
	primarySource, backupSources, err := s.normalizeSources(primarySource, backupSources)
	if err != nil {
		return nil, err
	}
	e.Sessions = sessions
	e.PrimarySource = primarySource
	e.BackupSources = backupSources
	if err := s.exchanges.Save(ctx, e); err != nil {
		return nil, logging.Error(ctx, s.log(ctx), "save exchange settings failed", err, "code", e.Code)
	}
	return e, nil
}

func (s *Service) normalizeSources(primary string, backups []string) (string, []string, error) {
	if strings.TrimSpace(primary) == "" && len(backups) == 0 {
		primary, backups = model.DefaultSources()
	}
	primary = strings.ToLower(strings.TrimSpace(primary))
	if !s.hasProvider(primary) {
		return "", nil, market.ErrDataSources
	}
	seen := map[string]struct{}{primary: {}}
	result := make([]string, 0, len(backups))
	for _, raw := range backups {
		source := strings.ToLower(strings.TrimSpace(raw))
		if source == "" {
			return "", nil, market.ErrDataSources
		}
		if !s.hasProvider(source) {
			return "", nil, market.ErrDataSources
		}
		if _, ok := seen[source]; ok {
			return "", nil, market.ErrDataSources
		}
		seen[source] = struct{}{}
		result = append(result, source)
	}
	return primary, result, nil
}

func (s *Service) hasProvider(name string) bool {
	for _, source := range s.providers {
		if source.Name() == name {
			return true
		}
	}
	return false
}

func symbolExchange(symbol string) string {
	code, _, _ := strings.Cut(symbol, ".")
	return code
}

type session struct{ open, close int }
type schedule struct {
	zone     *time.Location
	sessions []session
}
type schedules map[int64]schedule

func tradingHours(e *model.Exchange) (schedule, error) {
	zone, err := time.LoadLocation(e.TimeZone)
	if err != nil {
		return schedule{}, fmt.Errorf("load zone for %s: %w", e.Code, err)
	}
	sessions, err := parseSessions(e.Sessions)
	if err != nil {
		return schedule{}, fmt.Errorf("%s: %w", e.Code, err)
	}
	return schedule{zone, sessions}, nil
}

func parseSessions(rows []model.TradingSession) ([]session, error) {
	if len(rows) == 0 {
		return nil, market.ErrTradingHours
	}
	minute := func(clock string) int {
		t, err := time.Parse("15:04", clock)
		if len(clock) != 5 || err != nil {
			return -1
		}
		return t.Hour()*60 + t.Minute()
	}
	result := make([]session, len(rows))
	previous := 0
	for i, row := range rows {
		open, closeAt := minute(row.Open), minute(row.Close)
		if open < previous || closeAt <= open {
			return nil, market.ErrTradingHours
		}
		result[i] = session{open, closeAt}
		previous = closeAt
	}
	return result, nil
}

func (s *Service) schedules(ctx context.Context) (schedules, error) {
	rows, _, err := s.ListExchanges(ctx, &model.ListExchangesRequest{})
	if err != nil {
		return nil, err
	}
	result := make(schedules)
	for _, e := range rows {
		hours, err := tradingHours(e)
		if err != nil {
			return nil, logging.Error(ctx, s.log(ctx), "load exchange trading hours failed", err, "code", e.Code)
		}
		result[e.ID] = hours
	}
	return result, nil
}

func (hours schedule) sessionActive(now time.Time) bool {
	local := now.In(hours.zone)
	if local.Weekday() == time.Saturday || local.Weekday() == time.Sunday {
		return false
	}
	minute := local.Hour()*60 + local.Minute()
	for _, s := range hours.sessions {
		if minute >= s.open && minute <= s.close+30 {
			return true
		}
	}
	return false
}

func (hours schedule) at(day time.Time, minute int) time.Time {
	y, m, d := day.In(hours.zone).Date()
	return time.Date(y, m, d, minute/60, minute%60, 0, 0, hours.zone).UTC()
}

func (hours schedule) sessionClose(day time.Time) time.Time {
	return hours.at(day, hours.sessions[len(hours.sessions)-1].close)
}
