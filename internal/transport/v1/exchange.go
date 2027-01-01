package v1

import (
	"context"
	"errors"

	"connectrpc.com/connect/v2"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	marketv1 "github.com/51open-net/stocknest/pkg/gen/market/v1"
)

func exchangeMessage(e *model.Exchange) *marketv1.Exchange {
	backups := e.BackupSources
	if !e.SourcesConfigured {
		backups = nil
	}
	out := &marketv1.Exchange{Code: e.Code, Name: e.Name, TimeZone: e.TimeZone, PrimarySource: e.PrimarySource, BackupSources: append([]string(nil), backups...)}
	for _, session := range e.Sessions {
		out.Sessions = append(out.Sessions, &marketv1.TradingSession{Open: session.Open, Close: session.Close})
	}
	return out
}

func tradingSessions(rows []*marketv1.TradingSession) []model.TradingSession {
	sessions := make([]model.TradingSession, len(rows))
	for i, row := range rows {
		sessions[i] = model.TradingSession{Open: row.GetOpen(), Close: row.GetClose()}
	}
	return sessions
}

func (s *MarketService) ListExchanges(ctx context.Context, req *marketv1.ListExchangesRequest) (*marketv1.ListExchangesResponse, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	rows, total, err := s.market.ListExchanges(ctx, &model.ListExchangesRequest{Count: req.GetCount()})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "无法加载交易市场，请稍后重试")
	}
	out := &marketv1.ListExchangesResponse{Total: int32(total)}
	for _, e := range rows {
		out.Exchanges = append(out.Exchanges, exchangeMessage(e))
	}
	return out, nil
}

func (s *MarketService) AddExchange(ctx context.Context, req *marketv1.AddExchangeRequest) (*marketv1.AddExchangeResponse, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	e, err := exchangeResult(s.market.AddExchange(ctx, model.Exchange{
		Code: req.GetCode(), Name: req.GetName(), TimeZone: req.GetTimeZone(), Sessions: tradingSessions(req.GetSessions()),
		PrimarySource: req.GetPrimarySource(), BackupSources: req.GetBackupSources(),
	}))
	if err != nil {
		return nil, err
	}
	return &marketv1.AddExchangeResponse{Code: e.Code, Name: e.Name, TimeZone: e.TimeZone, Sessions: e.Sessions, PrimarySource: e.PrimarySource, BackupSources: e.BackupSources}, nil
}

func (s *MarketService) SetTradingHours(ctx context.Context, req *marketv1.SetTradingHoursRequest) (*marketv1.SetTradingHoursResponse, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	var result *model.Exchange
	var err error
	if req.GetPrimarySource() != "" || len(req.GetBackupSources()) > 0 {
		result, err = s.market.SetExchangeSettings(ctx, req.GetCode(), tradingSessions(req.GetSessions()), req.GetPrimarySource(), req.GetBackupSources())
	} else {
		result, err = s.market.SetTradingHours(ctx, req.GetCode(), tradingSessions(req.GetSessions()))
	}
	e, err := exchangeResult(result, err)
	if err != nil {
		return nil, err
	}
	return &marketv1.SetTradingHoursResponse{Code: e.Code, Name: e.Name, TimeZone: e.TimeZone, Sessions: e.Sessions, PrimarySource: e.PrimarySource, BackupSources: e.BackupSources}, nil
}

func exchangeResult(e *model.Exchange, err error) (*marketv1.Exchange, error) {
	switch {
	case err == nil:
		return exchangeMessage(e), nil
	case errors.Is(err, market.ErrExchangeExists):
		return nil, connect.NewError(connect.CodeAlreadyExists, "市场代码已存在")
	case errors.Is(err, market.ErrExchange):
		return nil, connect.NewError(connect.CodeInvalidArgument, "请检查市场代码、名称和时区")
	case errors.Is(err, market.ErrTradingHours):
		return nil, connect.NewError(connect.CodeInvalidArgument, "请按时间顺序填写当天的开市和闭市时间，时段不能重叠")
	case errors.Is(err, market.ErrDataSources):
		return nil, connect.NewError(connect.CodeInvalidArgument, "请选择有效且不重复的行情源")
	default:
		return nil, connect.NewError(connect.CodeInternal, "交易市场保存失败，请稍后重试")
	}
}
