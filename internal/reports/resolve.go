package reports

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tonic20/extworks-analytics/contracts"
)

var ErrRange = errors.New("invalid project or period")
var ErrFunnel = errors.New("unknown funnel")

type Period struct {
	Days int
	Live bool
	All  bool
}

func Resolve(ctx context.Context, pool *pgxpool.Pool, id, funnel string, period Period) (contracts.Project, error) {
	n := period.Days
	if !period.All && n != 7 && n != 30 && n != 90 && (n != 1 || !period.Live) {
		return contracts.Project{}, ErrRange
	}
	p, err := contracts.Lookup(ctx, pool, id, false)
	if err != nil {
		return p, err
	}
	f, ok := p.Funnel(funnel)
	if !ok {
		return p, ErrFunnel
	}
	if period.All && !f.AllTime {
		return p, ErrRange
	}
	p.Settings = f
	return p, nil
}
