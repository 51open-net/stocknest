package v1

import (
	"connectrpc.com/connect/v2"
	"context"
	"errors"
	"gorm.io/gorm"
	"slices"

	"github.com/51open-net/stocknest/internal/module/market"
	"github.com/51open-net/stocknest/internal/module/market/model"
	marketv1 "github.com/51open-net/stocknest/pkg/gen/market/v1"
)

func (s *MarketService) monitorUser(ctx context.Context, requireAdmin bool) (int64, bool, error) {
	token := requestCookie(ctx)
	if token == "" {
		return 0, false, connect.NewError(connect.CodeUnauthenticated, "请先登录")
	}
	session, err := s.users.Current(ctx, token)
	if err != nil || session.User == nil || session.User.ID <= 0 {
		return 0, false, connect.NewError(connect.CodeUnauthenticated, "登录已失效")
	}
	admin := session.User.Username != "" && slices.Contains(s.monitorAdmins, session.User.Username)
	if requireAdmin && !admin {
		return 0, false, connect.NewError(connect.CodePermissionDenied, "仅监控管理员可查看全局记录")
	}
	return session.User.ID, admin, nil
}

func taskMessage(r *model.TaskRun) *marketv1.TaskRun {
	if r == nil {
		return nil
	}
	return &marketv1.TaskRun{Id: r.ID, Task: r.Task, Instance: r.Instance, TriggerType: r.TriggerType, UserId: r.UserID,
		Scheduled: model.TaskMillis(r.Scheduled), Started: model.TaskMillis(r.Started), Finished: model.TaskMillis(r.Finished), Status: r.Status, Total: int32(r.Total),
		Succeeded: int32(r.Succeeded), Failed: int32(r.Failed), Empty: int32(r.Empty), Rows: int32(r.Rows), Message: r.Message}
}

func (s *MarketService) GetCollectionOverview(ctx context.Context, _ *marketv1.GetCollectionOverviewRequest) (*marketv1.GetCollectionOverviewResponse, error) {
	if _, _, err := s.monitorUser(ctx, true); err != nil {
		return nil, err
	}
	o, err := s.market.CollectionOverview(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "无法加载监控概览")
	}
	out := &marketv1.GetCollectionOverviewResponse{Today: int32(o.Today), Missed: int32(o.Missed), Success: int32(o.Success), Attempts: int32(o.Attempts), Incomplete: o.Incomplete, Now: o.Now}
	for _, line := range o.Schedules {
		row := &marketv1.ScheduleStatus{Instance: line.Instance, Task: line.Task, Status: line.Status, Heartbeat: line.Heartbeat, Next: line.Next, LastSuccess: line.LastSuccess, Last: taskMessage(line.Last)}
		for _, r := range line.Timeline {
			row.Timeline = append(row.Timeline, taskMessage(r))
		}
		out.Schedules = append(out.Schedules, row)
	}
	return out, nil
}

func (s *MarketService) ListTaskRuns(ctx context.Context, req *marketv1.ListTaskRunsRequest) (*marketv1.ListTaskRunsResponse, error) {
	if _, _, err := s.monitorUser(ctx, true); err != nil {
		return nil, err
	}
	if req.Start < 0 || req.End < 0 || req.End != 0 && req.End <= req.Start || req.Page < 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "无效的时间或页码")
	}
	switch req.PageSize {
	case 0, 10, 20, 50:
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, "每页条数应为 10、20 或 50")
	}
	pageSize := int(req.GetPageSize())
	if pageSize == 0 {
		pageSize = 20
	}
	runs, total, err := s.market.ListTaskRuns(ctx, &model.ListTaskRunsRequest{
		Task: req.Task, Status: req.Status, Symbol: req.Symbol, Start: req.Start, End: req.End,
		Page: int(req.Page), PageSize: pageSize, Count: req.GetCount(),
	})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "无法查询执行记录")
	}
	out := &marketv1.ListTaskRunsResponse{Total: int64(total)}
	for _, r := range runs {
		out.Runs = append(out.Runs, taskMessage(r))
	}
	return out, nil
}

func (s *MarketService) GetTaskRun(ctx context.Context, req *marketv1.GetTaskRunRequest) (*marketv1.GetTaskRunResponse, error) {
	if _, _, err := s.monitorUser(ctx, true); err != nil {
		return nil, err
	}
	if req.Id <= 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "无效批次")
	}
	row, items, err := s.market.GetTaskRun(ctx, req.Id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, "未找到执行记录")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "无法加载执行详情")
	}
	out := &marketv1.GetTaskRunResponse{Run: taskMessage(row)}
	for _, i := range items {
		out.Items = append(out.Items, &marketv1.TaskItem{Symbol: i.Symbol, Source: i.Source, Status: i.Status, First: model.TaskMillis(i.First), Last: model.TaskMillis(i.Last), Duration: i.Duration, Rows: int32(i.Rows), Message: i.Message, Fallback: i.Fallback, Attempt: model.TaskMillis(i.Attempt)})
	}
	return out, nil
}

func (s *MarketService) ListStockCollectionStatus(ctx context.Context, req *marketv1.ListStockCollectionStatusRequest) (*marketv1.ListStockCollectionStatusResponse, error) {
	_, admin, err := s.monitorUser(ctx, false)
	if err != nil {
		return nil, err
	}
	rows, total, err := s.market.StockStatus(ctx, &model.ListStockCollectionStatusRequest{SortBy: req.GetSortBy(), Count: req.GetCount()})
	if errors.Is(err, market.ErrSort) {
		return nil, connect.NewError(connect.CodeInvalidArgument, "不支持的排序字段")
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "无法加载股票采集状态")
	}
	out := &marketv1.ListStockCollectionStatusResponse{Admin: admin, Total: int32(total)}
	for _, r := range rows {
		out.Stocks = append(out.Stocks, &marketv1.StockCollectionStatus{Symbol: r.Symbol, Name: r.Name, Status: r.Status, Attempt: r.Attempt, Success: r.Success, Latest: r.Latest, Failures: int32(r.Failures)})
	}
	return out, nil
}
