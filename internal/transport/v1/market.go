package v1

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	"github.com/51open-net/stocknest/internal/module/user"
	marketv1 "github.com/51open-net/stocknest/pkg/gen/market/v1"
)

type MarketService struct {
	monitorAdmins []string
	users         user.Service
	market        market.Service
	logger        *slog.Logger
}

func NewMarketService(users user.Service, svc market.Service, logger *slog.Logger, admins ...string) *MarketService {
	return &MarketService{users: users, market: svc, logger: logger, monitorAdmins: admins}
}

func stockMessage(stock *model.Stock) *marketv1.Stock {
	return &marketv1.Stock{Symbol: stock.Symbol, Name: stock.Name, Currency: stock.Currency, CollectionEnabled: stock.CollectionEnabled}
}

func (s *MarketService) SearchStocks(ctx context.Context, req *marketv1.SearchStocksRequest) (*marketv1.SearchStocksResponse, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	matches, err := s.market.SearchStocks(ctx, req.GetName())
	if errors.Is(err, market.ErrStockName) {
		return nil, connect.NewError(connect.CodeInvalidArgument, "请输入 1 至 64 个字符的股票名称")
	}
	if err != nil {
		logFailure(ctx, s.logger, err, "SearchStocks", "name", req.GetName())
		return nil, connect.NewError(connect.CodeUnavailable, "股票搜索暂不可用，请稍后重试")
	}
	out := &marketv1.SearchStocksResponse{}
	for _, match := range matches {
		out.Matches = append(out.Matches, &marketv1.StockMatch{Symbol: match.Symbol, Name: match.Name})
	}
	return out, nil
}

func (s *MarketService) PreviewStock(ctx context.Context, req *marketv1.PreviewStockRequest) (*marketv1.PreviewStockResponse, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	stock, err := s.market.PreviewStock(ctx, req.GetSymbol())
	if err != nil {
		logFailure(ctx, s.logger, err, "PreviewStock", "symbol", req.GetSymbol())
		return nil, stockError(err, "无法获取股票信息，请稍后重试")
	}
	return &marketv1.PreviewStockResponse{Stock: stockMessage(stock), Exists: stock.ID != 0}, nil
}

func (s *MarketService) AddStock(ctx context.Context, req *marketv1.AddStockRequest) (*marketv1.AddStockResponse, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	stock, err := s.market.AddStock(ctx, req.GetSymbol())
	if err != nil {
		logFailure(ctx, s.logger, err, "AddStock", "symbol", req.GetSymbol())
		return nil, stockError(err, "股票保存失败，请稍后重试")
	}
	return &marketv1.AddStockResponse{Symbol: stock.Symbol, Name: stock.Name, Currency: stock.Currency, CollectionEnabled: stock.CollectionEnabled}, nil
}

func (s *MarketService) DeleteStock(ctx context.Context, req *marketv1.DeleteStockRequest) (*marketv1.DeleteStockResponse, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	if err := s.market.DeleteStock(ctx, req.GetSymbol()); err != nil {
		if errors.Is(err, market.ErrSymbol) || errors.Is(err, market.ErrStockName) {
			return nil, connect.NewError(connect.CodeInvalidArgument, "请选择股票库中的股票")
		}
		logFailure(ctx, s.logger, err, "DeleteStock", "symbol", req.GetSymbol())
		return nil, connect.NewError(connect.CodeInternal, "无法删除股票，请稍后重试")
	}
	return &marketv1.DeleteStockResponse{}, nil
}

func (s *MarketService) ListStocks(ctx context.Context, req *marketv1.ListStocksRequest) (*marketv1.ListStocksResponse, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	stocks, total, err := s.market.ListStocks(ctx, &model.ListStocksRequest{SortBy: req.GetSortBy(), Count: req.GetCount()})
	if err != nil {
		logFailure(ctx, s.logger, err, "ListStocks", "sort_by", req.GetSortBy())
		return nil, connect.NewError(connect.CodeInternal, "无法加载股票库，请稍后重试")
	}
	out := &marketv1.ListStocksResponse{Total: int32(total)}
	for _, stock := range stocks {
		out.Stocks = append(out.Stocks, stockMessage(stock))
	}
	return out, nil
}

func (s *MarketService) SetStockCollection(ctx context.Context, req *marketv1.SetStockCollectionRequest) (*marketv1.Stock, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	if req.Enabled == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "请指定是否开启采集")
	}
	stock, err := s.market.SetStockCollection(ctx, req.GetSymbol(), req.GetEnabled())
	if errors.Is(err, market.ErrSymbol) {
		return nil, connect.NewError(connect.CodeInvalidArgument, "请选择股票库中的股票")
	}
	if err != nil {
		logFailure(ctx, s.logger, err, "SetStockCollection", "symbol", req.GetSymbol())
		return nil, connect.NewError(connect.CodeInternal, "无法更新采集设置")
	}
	return stockMessage(stock), nil
}

func (s *MarketService) ListQuotes(ctx context.Context, req *marketv1.ListQuotesRequest) (*marketv1.ListQuotesResponse, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	quotes, total, err := s.latestQuotes(ctx, req.GetCount())
	if err != nil {
		logFailure(ctx, s.logger, err, "ListQuotes")
		return nil, connect.NewError(connect.CodeInternal, "无法加载行情，请稍后重试")
	}
	return &marketv1.ListQuotesResponse{Quotes: quotes, Total: int32(total)}, nil
}

func (s *MarketService) GetMinutes(ctx context.Context, req *marketv1.GetMinutesRequest) (*marketv1.GetMinutesResponse, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	rows, err := s.market.GetMinutes(ctx, req.GetSymbol(), req.GetDate())
	if err != nil {
		logFailure(ctx, s.logger, err, "GetMinutes", "symbol", req.GetSymbol())
		return nil, klineError(err)
	}
	out := &marketv1.GetMinutesResponse{}
	for _, row := range rows {
		out.Minutes = append(out.Minutes, klineMessage(row))
	}
	return out, nil
}

func (s *MarketService) GetKLines(ctx context.Context, req *marketv1.GetKLinesRequest) (*marketv1.GetKLinesResponse, error) {
	if _, err := currentUserID(ctx, s.users); err != nil {
		return nil, err
	}
	lines, err := s.market.GetKLines(ctx, req.GetSymbol(), req.GetDate())
	if err != nil {
		logFailure(ctx, s.logger, err, "GetKLines", "symbol", req.GetSymbol())
		return nil, klineError(err)
	}
	out := &marketv1.GetKLinesResponse{}
	for _, h := range lines.Hours {
		line := model.MinuteKLine(*h)
		out.Hours = append(out.Hours, klineMessage(&line))
	}
	if lines.Day != nil {
		line := model.MinuteKLine(*lines.Day)
		out.Day = klineMessage(&line)
	}
	return out, nil
}

func (s *MarketService) PullMinutes(ctx context.Context, req *marketv1.PullMinutesRequest) (*marketv1.PullMinutesResponse, error) {
	id, err := currentUserID(ctx, s.users)
	if err != nil {
		return nil, err
	}
	start, startErr := time.Parse(time.RFC3339, req.GetStart())
	end, endErr := time.Parse(time.RFC3339, req.GetEnd())
	if startErr != nil || endErr != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "请填写完整的起止时间")
	}
	input := req.GetSymbol()
	if len(req.GetSymbols()) > 0 {
		input = strings.Join(req.GetSymbols(), ",")
	}
	rows, err := s.market.PullMinutes(ctx, id, input, start, end)
	switch {
	case errors.Is(err, market.ErrRange):
		return nil, connect.NewError(connect.CodeInvalidArgument, "请按分钟选择有效区间，结束时间不能晚于当前时间")
	case errors.Is(err, market.ErrSymbol):
		return nil, connect.NewError(connect.CodeInvalidArgument, "请选择已开启采集的股票")
	case err != nil:
		logFailure(ctx, s.logger, err, "PullMinutes")
		return nil, connect.NewError(connect.CodeInternal, "无法加载股票库")
	}
	out := &marketv1.PullMinutesResponse{}
	for _, r := range rows {
		row := &marketv1.MinuteResult{Symbol: r.Symbol, Count: int32(r.Count), Source: r.Source}
		if r.Err != nil {
			row.Error = "拉取或保存失败，请稍后重试"
		} else if r.Count > 0 {
			row.First = r.First.Format(time.RFC3339)
			row.Last = r.Last.Format(time.RFC3339)
		}
		out.Results = append(out.Results, row)
	}
	return out, nil
}

func klineError(err error) error {
	switch {
	case errors.Is(err, market.ErrSymbol):
		return connect.NewError(connect.CodeInvalidArgument, "请选择股票库中的股票")
	case errors.Is(err, market.ErrRange):
		return connect.NewError(connect.CodeInvalidArgument, "请按 YYYY-MM-DD 填写交易所当地日期，不能选择未来日期")
	default:
		return connect.NewError(connect.CodeInternal, "无法查询 K 线")
	}
}

func klineMessage(row *model.MinuteKLine) *marketv1.KLine {
	line := &marketv1.KLine{OpenTime: row.OpenTime.UTC().Format(time.RFC3339), Close: row.Close, Volume: row.Volume, Source: row.Source, Provisional: row.ID == 0}
	if row.Open != nil {
		line.Open = *row.Open
	}
	if row.High != nil {
		line.High = *row.High
	}
	if row.Low != nil {
		line.Low = *row.Low
	}
	return line
}

func stockError(err error, fallback string) error {
	switch {
	case errors.Is(err, market.ErrSymbol):
		return connect.NewError(connect.CodeInvalidArgument, "请输入沪深 A 股六位代码、港股五位代码或美股字母代码")
	case errors.Is(err, market.ErrUnavailable):
		return connect.NewError(connect.CodeUnavailable, "未获取到有效行情，请检查股票代码或稍后重试")
	default:
		return connect.NewError(connect.CodeInternal, fallback)
	}
}

func (s *MarketService) latestQuotes(ctx context.Context, count bool) ([]*marketv1.Quote, int, error) {
	rows, total, err := s.market.ListQuotes(ctx, &model.ListQuotesRequest{Count: count})
	if err != nil {
		return nil, 0, err
	}
	result := make([]*marketv1.Quote, 0, len(rows))
	for _, q := range rows {
		result = append(result, &marketv1.Quote{
			Symbol: q.Symbol, Name: q.Name, Currency: q.Currency,
			Price: q.Price, PreviousClose: q.PreviousClose, Open: q.Open, High: q.High, Low: q.Low,
			ChangePercent: q.ChangePercent, Volume: q.Volume,
			QuotedAt: q.OpenTime.In(model.ExchangeZone(q.Currency)).Format(time.RFC3339),
		})
	}
	return result, total, nil
}
