package driver

import (
	"context"
	"database/sql/driver"
	"fmt"
	"sync/atomic"

	athenatypes "github.com/aws/aws-sdk-go-v2/service/athena/types"
	"github.com/grafana/athena-datasource/pkg/athena/api"
	"github.com/grafana/grafana-aws-sdk/pkg/awsds"
	sqlAPI "github.com/grafana/grafana-aws-sdk/pkg/sql/api"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

var _ awsds.AsyncDB = &conn{}

type conn struct {
	api           *api.API
	engineVersion *atomic.Pointer[api.EffectiveEngineVersion]
	closed        bool
}

func newConnection(api *api.API, engineVersion *atomic.Pointer[api.EffectiveEngineVersion]) *conn {
	return &conn{
		api:           api,
		engineVersion: engineVersion,
	}
}

func (c *conn) StartQuery(ctx context.Context, query string, args ...interface{}) (string, error) {
	output, err := c.api.Execute(ctx, &sqlAPI.ExecuteQueryInput{Query: query})
	if err != nil {
		return "", err
	}
	return output.ID, nil
}

func (c *conn) GetQueryID(ctx context.Context, query string, args ...interface{}) (bool, string, error) {
	return c.api.GetQueryID(ctx, query, args)
}

func (c *conn) QueryStatus(ctx context.Context, queryID string) (awsds.QueryStatus, error) {
	status, err := c.api.Status(ctx, &sqlAPI.ExecuteQueryOutput{ID: queryID})
	if err != nil {
		return awsds.QueryUnknown, err
	}
	var returnStatus awsds.QueryStatus
	switch athenatypes.QueryExecutionState(status.State) {
	case athenatypes.QueryExecutionStateQueued:
		returnStatus = awsds.QuerySubmitted
	case athenatypes.QueryExecutionStateRunning:
		returnStatus = awsds.QueryRunning
	case athenatypes.QueryExecutionStateSucceeded:
		returnStatus = awsds.QueryFinished
	case athenatypes.QueryExecutionStateCancelled:
		returnStatus = awsds.QueryCanceled
	case athenatypes.QueryExecutionStateFailed:
		returnStatus = awsds.QueryFailed
	}
	backend.Logger.Debug("QueryStatus", "state", status.State, "queryID", queryID)
	return returnStatus, nil
}

func (c *conn) CancelQuery(ctx context.Context, queryID string) error {
	// use the request context so the cancel is made as the same user as the query
	return c.api.CancelQuery(ctx, nil, queryID)
}

func (c *conn) GetRows(ctx context.Context, queryID string) (driver.Rows, error) {
	if version := c.engineVersion.Load(); version != nil && *version == api.EffectiveEngineVersionDuckDB {
		return NewArrowRows(ctx, c.api.Client, queryID)
	}
	return NewRows(ctx, c.api.Client, queryID)
}

func (c *conn) Ping(ctx context.Context) error {
	_, err := c.api.Execute(ctx, &sqlAPI.ExecuteQueryInput{Query: "SELECT 1"})
	if err != nil {
		return err
	}
	return nil
}

func (c *conn) Begin() (driver.Tx, error) {
	return nil, fmt.Errorf("athena driver doesn't support begin statements")
}

func (c *conn) Prepare(query string) (driver.Stmt, error) {
	return nil, fmt.Errorf("athena driver doesn't support prepared statements")
}

func (c *conn) Close() error {
	c.closed = true
	return nil
}
