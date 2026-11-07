package bridge

import (
	"context"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/monitoring"
)

type MonitoringBackend interface {
	MonitoringView(context.Context, monitoring.Query) (monitoring.View, error)
}

type MonitoringService struct{ backend MonitoringBackend }

func NewMonitoringService(backend MonitoringBackend) *MonitoringService {
	return &MonitoringService{backend: backend}
}
func (s *MonitoringService) View(ctx context.Context, input monitoring.Query) (monitoring.View, error) {
	return s.backend.MonitoringView(ctx, input)
}
