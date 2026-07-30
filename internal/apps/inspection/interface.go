package inspection

import "context"

const AppName = "inspection"

type Service interface {
	ListNamespaces(ctx context.Context) ([]string, error)
	TestConnection(ctx context.Context, target string) (string, error)
	Collect(ctx context.Context, req GenerateRequest) (InspectionReport, error)
}
